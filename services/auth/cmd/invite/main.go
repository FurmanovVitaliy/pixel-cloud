// Command invite makes invites on the server of auth: the first one, before any
// ADMIN exists, and invites to the ADMIN role, which the API never makes. It also gives the
// ADMIN role to an existing account and sets a new password, the only way to reset one.
//
//	invite -config config/source-auth.yaml            prints a code for a USER account
//	invite -config config/source-auth.yaml -admin     prints a code for an ADMIN account
//	invite -config config/source-auth.yaml -promote a@b.c
//	invite -config config/source-auth.yaml -password a@b.c   asks for a new password
package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	postgreClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/postgre"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/postgres"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/config"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
	"golang.org/x/term"
)

const roleAdmin = 1

func main() {
	admin := flag.Bool("admin", false, "make an invite to an account with the ADMIN role")
	promote := flag.String("promote", "", "give the ADMIN role to the account with this email instead")
	password := flag.String("password", "", "set a new password of the account with this email instead")
	remove := flag.String("delete", "", "delete the account with this email, its sessions and, with -saves-dir, its data in the hub instead")
	savesDir := flag.String("saves-dir", "", "with -delete: the hub's saves.dir on this machine")

	configPath := flag.String("config", os.Getenv("CONFIG_PATH"), "path to auth's config file (or CONFIG_PATH)")

	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		fail("load the configuration", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	client, err := postgreClient.New(ctx, (*postgreClient.Config)(&cfg.Postgres))
	if err != nil {
		fail("connect to the database", err)
	}
	defer client.Close()

	hmacKey, encKey, err := cfg.EmailKeys()
	if err != nil {
		fail("read the email keys", err)
	}

	emails, err := postgres.NewEmailCodec(hmacKey, encKey)
	if err != nil {
		fail("read the email keys", err)
	}

	db := postgres.New(client, emails)

	if *password != "" {
		rc, newErr := redisClient.New(ctx, (*redisClient.Config)(&cfg.Redis))
		if newErr != nil {
			fail("connect to Redis", newErr)
		}
		defer func() { _ = rc.Close() }()

		setPassword(ctx, db, redis.New(rc), *password)

		return
	}

	if *remove != "" {
		rc, newErr := redisClient.New(ctx, (*redisClient.Config)(&cfg.Redis))
		if newErr != nil {
			fail("connect to Redis", newErr)
		}
		defer func() { _ = rc.Close() }()

		deleteAccount(ctx, db, redis.New(rc), *remove, *savesDir)

		return
	}

	if *promote != "" {
		if setRoleErr := db.SetRole(ctx, *promote, roleAdmin); setRoleErr != nil {
			fail("give the ADMIN role", setRoleErr)
		}

		fmt.Printf("%s is an ADMIN now\n", *promote)

		return
	}

	role := int32(0)
	if *admin {
		role = roleAdmin
	}

	code, hash, err := invites.NewCode()
	if err != nil {
		fail("make a code", err)
	}

	expiresAt := time.Now().Add(invites.TTL)
	if _, err := db.CreateInvite(ctx, hash, role, 0, expiresAt); err != nil {
		fail("store the invite", err)
	}

	fmt.Printf("%s\nvalid until %s\n", code, expiresAt.Format(time.RFC3339))
}

// passwordRule is the rule of RegisterRequest.password in sso.proto.
var passwordRule = regexp.MustCompile(`^[A-Za-z\d!@#$%^&*]{8,100}$`)

// setPassword asks for a new password twice, without echo, stores its hash and ends every
// session of the account: a password is reset when it may have leaked.
func setPassword(ctx context.Context, db *postgres.Storage, sessions *redis.Storage, email string) {
	user, err := db.UserByEmail(ctx, email)
	if err != nil {
		fail("find the account", err)
	}

	if user.Provider != "local" {
		// An OAuth account logs in through its provider; a password would add a second way in.
		fail("set the password", fmt.Errorf("the account logs in with %s, not with a password", user.Provider))
	}

	fmt.Fprint(os.Stderr, "new password: ")

	first, err := term.ReadPassword(int(os.Stdin.Fd()))

	fmt.Fprintln(os.Stderr)

	if err != nil {
		fail("read the password", err)
	}

	fmt.Fprint(os.Stderr, "again: ")

	second, err := term.ReadPassword(int(os.Stdin.Fd()))

	fmt.Fprintln(os.Stderr)

	if err != nil {
		fail("read the password", err)
	}

	if !bytes.Equal(first, second) {
		fail("set the password", errors.New("the two passwords differ"))
	}

	if !passwordRule.Match(first) {
		fail("set the password", errors.New("8–100 characters: Latin letters, digits and !@#$%^&*"))
	}

	hash, err := account.HashPassword(string(first))
	if err != nil {
		fail("hash the password", err)
	}

	if updateErr := db.Update(ctx, user.ID, nil, nil, &hash, nil, nil); updateErr != nil {
		fail("store the password", updateErr)
	}

	// Postgres and Redis share no transaction, so a failure here is reported and the
	// command can be run again.
	ended, err := endSessions(ctx, sessions, user.ID)
	if err != nil {
		fail("end the sessions (the password IS changed)", err)
	}

	fmt.Printf("the password of %s is changed; %d sessions ended\n", email, ended)
}

// endSessions revokes the user's live sessions as BlockUser does and returns how many.
func endSessions(ctx context.Context, sessions *redis.Storage, userID int64) (int, error) {
	list, err := sessions.GetByParam(ctx, account.SessionKey{UserID: userID})
	if err != nil {
		return 0, err
	}

	ended := 0

	for i := range list {
		sess := &list[i]
		if sess.Status != 0 {
			continue
		}

		if err := sessions.Revoke(ctx, sess.ID); err != nil {
			return ended, err
		}

		ended++
	}

	return ended, nil
}

// deleteAccount deletes an account after a confirmation: its sessions first, so the hub ends
// a game in progress, then the copies of its data the hub keeps in savesDir, then
// the account itself. Each step can be run again after a failure.
func deleteAccount(ctx context.Context, db *postgres.Storage, sessions *redis.Storage, email, savesDir string) {
	user, err := db.UserByEmail(ctx, email)
	if err != nil {
		fail("find the account", err)
	}

	fmt.Fprintf(os.Stderr, "delete the account %s (user_%d) and its data for good? Type yes: ", email, user.ID)

	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if strings.TrimSpace(answer) != "yes" {
		fail("delete the account", errors.New("not confirmed"))
	}

	ended, err := endSessions(ctx, sessions, user.ID)
	if err != nil {
		fail("end the sessions", err)
	}

	removed := 0
	if savesDir != "" {
		if removed, err = deleteSaves(savesDir, user.ID); err != nil {
			fail("delete the data in the hub (the sessions ARE ended)", err)
		}
	}

	if err := db.Delete(ctx, user.ID); err != nil {
		fail("delete the account (the sessions and data ARE gone)", err)
	}

	fmt.Printf("deleted %s: %d sessions ended, %d copies of its data removed\n", email, ended, removed)

	if savesDir == "" {
		fmt.Printf("the hub may still keep its data: remove user_%d.*.tar.gz from the hub's saves.dir, or run again with -saves-dir\n", user.ID)
	}
}

// deleteSaves removes the copies of the user's data the hub keeps in dir. It first
// marks the user deleted there: the hub keeps no upload of a marked user, the final one a
// session's end still allows included. The mark's name is the hub's
// saves.DeletedMark.
func deleteSaves(dir string, userID int64) (int, error) {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return 0, fmt.Errorf("%s is not the hub's saves directory", dir)
	}

	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("user_%d.deleted", userID)), nil, 0o600); err != nil {
		return 0, err
	}

	copies, err := filepath.Glob(filepath.Join(dir, fmt.Sprintf("user_%d.*.tar.gz", userID)))
	if err != nil {
		return 0, err
	}

	for _, c := range copies {
		if err := os.Remove(c); err != nil {
			return 0, err
		}
	}

	return len(copies), nil
}

func fail(what string, err error) {
	fmt.Fprintf(os.Stderr, "invite: failed to %s: %v\n", what, err)
	os.Exit(1)
}
