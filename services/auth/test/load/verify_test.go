//go:build load

// Package load measures auth's hot paths on real Redis and Postgres: VerifyAccess and SessionAlive,
// which the hub calls on every call of every player. Run by scripts/load (AUTH_LOAD_POSTGRES and AUTH_LOAD_REDIS).
package load

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	postgreClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/postgre"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/postgres"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/adapters/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/sessions/token"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	appID     = 1
	appSecret = "load-test-secret-0000000000000000000000000000000000"
	// players is R29's 10 000 players, each with a live session.
	players = 10_000
)

// stack is auth over its real stores with pools of the given size, and the players' credentials.
type stack struct {
	svc   *sessions.Service
	creds [][2]string // access token, session id
	// close ends the stack's pools: Postgres takes 100 connections in all, and the pools of the
	// stacks before would take them.
	close func()
}

func newStack(b *testing.B, pool int) stack {
	b.Helper()

	pgURL, redisAddr := os.Getenv("AUTH_LOAD_POSTGRES"), os.Getenv("AUTH_LOAD_REDIS")
	if pgURL == "" || redisAddr == "" {
		b.Skip("AUTH_LOAD_POSTGRES and AUTH_LOAD_REDIS are not set")
	}

	ctx := quiet()

	migrate(b, pgURL)

	u, err := url.Parse(pgURL)
	if err != nil {
		b.Fatal(err)
	}

	password, _ := u.User.Password()

	pg, err := postgreClient.New(ctx, &postgreClient.Config{
		Host: u.Hostname(), Port: u.Port(), Username: u.User.Username(), Password: password, Database: strings.TrimPrefix(u.Path, "/"),
		MaxConns: int32(pool), MaxAttempts: 1, RetryDelay: time.Millisecond, ConnTimeout: 5 * time.Second, QueryTimeout: 5 * time.Second,
	})
	if err != nil {
		b.Fatal(err)
	}

	host, port, _ := net.SplitHostPort(redisAddr)

	rdb, err := redisClient.New(ctx, &redisClient.Config{
		Host: host, Port: port, Password: os.Getenv("AUTH_LOAD_REDIS_PASSWORD"),
		MaxAttempts: 1, RetryDelay: time.Millisecond, DialTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, PoolSize: pool,
	})
	if err != nil {
		b.Fatal(err)
	}

	codec, err := postgres.NewEmailCodec(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 32))
	if err != nil {
		b.Fatal(err)
	}

	store := postgres.New(pg, codec)
	svc := sessions.New(slog.New(slog.DiscardHandler), store, store, map[int32]string{appID: appSecret}, redis.New(rdb), 15*time.Minute, time.Hour)

	hash, err := account.HashPassword("password-1")
	if err != nil {
		b.Fatal(err)
	}

	s := stack{svc: svc, close: func() { pg.Close(); _ = rdb.Close() }}

	for i := range players {
		email := fmt.Sprintf("player%d@example.com", i)
		if err := store.Register(ctx, email, "player"+strconv.Itoa(i), hash, "", "local"); err != nil {
			b.Fatal(err)
		}

		user, err := store.UserByEmail(ctx, email)
		if err != nil {
			b.Fatal(err)
		}

		login, err := svc.Open(ctx, user, appID, "203.0.113.1", "load")
		if err != nil {
			b.Fatal(err)
		}

		s.creds = append(s.creds, [2]string{login.AccessToken, login.SessionID})
	}

	return s
}

// quiet returns a background context for benchmark runs.
func quiet() context.Context {
	return context.Background()
}

// migrate empties the database and applies the migrations, as the storage tests do.
func migrate(b *testing.B, dsn string) {
	b.Helper()

	ctx := context.Background()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		b.Fatal(err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, "DROP SCHEMA public CASCADE; CREATE SCHEMA public;"); err != nil {
		b.Fatal(err)
	}

	files, _ := filepath.Glob("../../migrations/*.up.sql")
	sort.Slice(files, func(i, j int) bool { return number(files[i]) < number(files[j]) })

	for _, f := range files {
		sql, err := os.ReadFile(f)
		if err != nil {
			b.Fatal(err)
		}

		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			b.Fatal(f, err)
		}
	}
}

func number(path string) int {
	n, _ := strconv.Atoi(strings.SplitN(filepath.Base(path), "_", 2)[0])
	return n
}

// BenchmarkVerifyAccess is the hub asking who a player is, from many goroutines at once, with pools
// of 10, 50 and 100 connections: how many checks a second one copy of auth answers, and what the
// pool size changes.
func BenchmarkVerifyAccess(b *testing.B) {
	for _, pool := range []int{10, 50, 100} {
		// Made once: b.Run calls its function again for each b.N it tries.
		s := newStack(b, pool)

		b.Run(fmt.Sprintf("pool=%d", pool), func(b *testing.B) {
			ctx := quiet()

			b.SetParallelism(16)
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				i := 0
				for pb.Next() {
					c := s.creds[i%len(s.creds)]
					if _, err := s.svc.VerifyAccess(ctx, c[0], c[1]); err != nil {
						b.Error(err)
						return
					}

					i++
				}
			})
		})

		s.close()
	}
}

// BenchmarkSessionAlive is the hub asking, while a player plays, whether their session still holds,
// with a pool of 50 connections.
func BenchmarkSessionAlive(b *testing.B) {
	s := newStack(b, 50)
	defer s.close()

	ids := make([]int64, len(s.creds))
	for i, c := range s.creds {
		claims, err := token.ExtractUnverifiedAccessTokenClaims(c[0])
		if err != nil {
			b.Fatal(err)
		}

		ids[i] = claims.UID
	}

	ctx := quiet()

	b.SetParallelism(16)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			n := i % len(s.creds)
			if alive, err := s.svc.SessionAlive(ctx, ids[n], s.creds[n][1]); err != nil || !alive {
				b.Error(alive, err)
				return
			}

			i++
		}
	})
}
