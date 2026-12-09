package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	postgreClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/postgre"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/invites"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Storage is the accounts in Postgres.
type Storage struct {
	client postgreClient.PostgresClient
	emails *EmailCodec
}

// New is the storage of users; emails go in and out through the codec, sealed.
func New(client postgreClient.PostgresClient, emails *EmailCodec) *Storage {
	return &Storage{client: client, emails: emails}
}

// steamLookupPrefix keeps the Steam ids, sealed with the email keys, apart from the emails.
const steamLookupPrefix = "steam:"

// userColumns are what scanUser reads, in order.
const userColumns = `id, email_hmac, email_enc, username, pass_hash, provider, avatar_url, role, is_blocked, steam_id_hmac, steam_id_enc, password_derived, email_verified_at IS NOT NULL`

func (s *Storage) scanUser(row pgx.Row) (account.User, error) {
	var (
		user                                     account.User
		lookup, sealed, steamLookup, steamSealed []byte
	)
	if err := row.Scan(&user.ID, &lookup, &sealed, &user.Username, &user.PassHash, &user.Provider, &user.Avatar, &user.Role, &user.IsBlocked, &steamLookup, &steamSealed, &user.PasswordDerived, &user.EmailVerified); err != nil {
		return account.User{}, err
	}
	// A Steam id that does not open is as good as unlinked: the player links it again.
	if steamSealed != nil {
		if id, err := s.emails.Open(steamSealed, steamLookup); err == nil {
			user.SteamID, _ = strconv.ParseUint(strings.TrimPrefix(id, steamLookupPrefix), 10, 64)
		}
	}

	email, err := s.emails.Open(sealed, lookup)
	if err != nil {
		return user, apperror.Wrap(err, account.ErrEmailUnreadable)
	}

	user.Email = email

	return user, nil
}

func formatQuery(q string) string {
	return strings.ReplaceAll(strings.ReplaceAll(q, "\t", ""), "\n", " ")
}

// Register saves a new user.
func (s *Storage) Register(ctx context.Context, email, username, passHash, avatarURL, provider string) (err error) {
	const op = "storage.postgres.Register"

	log := slog.Default().With(slog.String("op", op))

	var id int64

	lookup, sealed, err := s.emails.Seal(email)
	if err != nil { //coverage:ignore Seal fails only on crypto/rand
		return apperror.Wrap(err, account.ErrInternal)
	}

	q := `INSERT INTO users (email_hmac, email_enc, username, pass_hash, avatar_url, provider) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`
	log.DebugContext(ctx, "SQL register query:", slog.String("query", formatQuery(q)))

	if err := s.client.QueryRow(ctx, q, lookup, sealed, username, passHash, avatarURL, provider).Scan(&id); err != nil {
		return userWriteError(err)
	}

	return nil
}

// UserByEmail returns the user with the email.
func (s *Storage) UserByEmail(ctx context.Context, email string) (account.User, error) {
	const op = "storage.postgres.UserByEmail"

	log := slog.Default().With(slog.String("op", op))
	q := `SELECT ` + userColumns + ` FROM users WHERE email_hmac = $1`

	log.DebugContext(ctx, "SQL user query:", slog.String("query", formatQuery(q)))

	user, err := s.scanUser(s.client.QueryRow(ctx, q, s.emails.Lookup(email)))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return account.User{}, account.ErrUserNotFound
		}

		pgErr := &pgconn.PgError{}
		if errors.As(err, &pgErr) {
			return account.User{}, apperror.Wrap(err, account.ErrInternal).AddLogFields(pgErrorFields(pgErr))
		}

		return account.User{}, apperror.Wrap(err, account.ErrInternal)
	}

	return user, nil
}

// UserByID returns the user with the id.
func (s *Storage) UserByID(ctx context.Context, id int64) (account.User, error) {
	const op = "storage.postgres.UserByID"

	log := slog.Default().With(slog.String("operation", op), slog.Int64("id", id))
	q := `SELECT ` + userColumns + ` FROM users WHERE id = $1`

	log.DebugContext(ctx, "SQL user query:", slog.String("query", formatQuery(q)))

	user, err := s.scanUser(s.client.QueryRow(ctx, q, id))
	if errors.Is(err, account.ErrEmailUnreadable) {
		return user, err
	}

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return account.User{}, account.ErrUserNotFound
		}

		pgErr := &pgconn.PgError{}
		if errors.As(err, &pgErr) {
			return account.User{}, apperror.Wrap(err, account.ErrInternal).AddLogFields(pgErrorFields(pgErr))
		}

		return account.User{}, apperror.Wrap(err, account.ErrInternal)
	}

	return user, nil
}

// Update changes the user's fields that are not nil.
func (s *Storage) Update(ctx context.Context, userID int64, email, username, passHash, avatarURL *string, isBlocked *bool) error {
	const op = "storage.postgres.UpdateUser"

	log := slog.Default().With(slog.String("operation", op), slog.Int64("id", userID))

	updates := map[string]any{}

	if email != nil {
		lookup, sealed, err := s.emails.Seal(*email)
		if err != nil { //coverage:ignore Seal fails only on crypto/rand
			return apperror.Wrap(err, account.ErrInternal)
		}

		updates["email_hmac"], updates["email_enc"] = lookup, sealed
	}

	if username != nil {
		updates["username"] = *username
	}

	if passHash != nil {
		updates["pass_hash"] = *passHash
		// A password is set only from the browser's derived value.
		updates["password_derived"] = true
	}

	if avatarURL != nil {
		updates["avatar_url"] = *avatarURL
	}

	if isBlocked != nil {
		updates["is_blocked"] = *isBlocked
	}

	// Nothing to change: return
	if len(updates) == 0 {
		return nil
	}

	// Build the SQL query dynamically
	setClauses := []string{}
	args := []any{}
	argID := 1

	for field, value := range updates {
		setClauses = append(setClauses, fmt.Sprintf("%s = $%d", field, argID))
		args = append(args, value)
		argID++
	}

	query := fmt.Sprintf("UPDATE users SET %s WHERE id = $%d", strings.Join(setClauses, ", "), argID)

	args = append(args, userID)

	log.DebugContext(ctx, "SQL update query:", slog.String("query", formatQuery(query)))

	// Run the query
	_, err := s.client.Exec(ctx, query, args...)
	if err != nil {
		return userWriteError(err)
	}

	return nil
}

// Delete removes the user with the id.
func (s *Storage) Delete(ctx context.Context, id int64) error {
	const op = "storage.postgres.Delete"

	log := slog.Default().With(slog.String("operation", op), slog.Int64("id", id))

	q := `DELETE FROM users WHERE id = $1`

	log.DebugContext(ctx, "SQL delete query:", slog.String("query", formatQuery(q)))

	if _, err := s.client.Exec(ctx, q, id); err != nil {
		pgErr := &pgconn.PgError{}
		if errors.As(err, &pgErr) {
			return apperror.Wrap(err, account.ErrInternal).AddLogFields(pgErrorFields(pgErr))
		}

		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}

// App returns the app with the id.
func (s *Storage) App(ctx context.Context, id int32) (account.App, error) {
	const op = "storage.postgres.App"

	log := slog.Default().With(slog.String("operation", op), slog.Int("id", int(id)))

	var app account.App

	q := `SELECT id, name, address FROM apps WHERE id = $1`

	log.DebugContext(ctx, "SQL app query:", slog.String("query", formatQuery(q)))

	row := s.client.QueryRow(ctx, q, id)
	if err := row.Scan(&app.ID, &app.Name, &app.Address); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return account.App{}, account.ErrAppNotFound
		}

		pgErr := &pgconn.PgError{}
		if errors.As(err, &pgErr) {
			return account.App{}, apperror.Wrap(err, account.ErrInternal).AddLogFields(pgErrorFields(pgErr))
		}

		return account.App{}, apperror.Wrap(err, account.ErrInternal)
	}

	return app, nil
}

// CreateInvite stores an invite to an account with the role and returns its id; createdBy
// is 0 for an invite made on the server itself.
func (s *Storage) CreateInvite(ctx context.Context, codeHash []byte, role int32, createdBy int64, expiresAt time.Time) (int64, error) {
	var creator *int64
	if createdBy != 0 {
		creator = &createdBy
	}

	var id int64

	q := `INSERT INTO invites (code_hash, role, created_by, expires_at) VALUES ($1, $2, $3, $4) RETURNING id`
	if err := s.client.QueryRow(ctx, q, codeHash, role, creator, expiresAt).Scan(&id); err != nil {
		return 0, apperror.Wrap(err, account.ErrInternal)
	}

	return id, nil
}

// RevokeInvite deletes an invite; an unknown one, or one already used and so deleted, is
// ErrInviteInvalid.
func (s *Storage) RevokeInvite(ctx context.Context, id int64) error {
	tag, err := s.client.Exec(ctx, `DELETE FROM invites WHERE id = $1`, id)
	if err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	if tag.RowsAffected() == 0 {
		return account.ErrInviteInvalid
	}

	return nil
}

// DeleteExpiredInvites deletes the invites that expired and returns how many. Used ones are
// gone already: nobody keeps who invited whom.
func (s *Storage) DeleteExpiredInvites(ctx context.Context) (int64, error) {
	tag, err := s.client.Exec(ctx, `DELETE FROM invites WHERE expires_at <= CURRENT_TIMESTAMP`)
	if err != nil {
		return 0, apperror.Wrap(err, account.ErrInternal)
	}

	return tag.RowsAffected(), nil
}

// Invites returns the invites still open, newest first; expired ones go on the next CreateInvite.
func (s *Storage) Invites(ctx context.Context) ([]invites.Invite, error) {
	q := `SELECT id, role, created_at, expires_at FROM invites WHERE expires_at > now() ORDER BY created_at DESC, id DESC`

	rows, err := s.client.Query(ctx, q)
	if err != nil {
		return nil, apperror.Wrap(err, account.ErrInternal)
	}
	defer rows.Close()

	var list []invites.Invite

	for rows.Next() {
		var inv invites.Invite
		if err := rows.Scan(&inv.ID, &inv.Role, &inv.CreatedAt, &inv.ExpiresAt); err != nil { //coverage:ignore the columns are the migrations', of these types
			return nil, apperror.Wrap(err, account.ErrInternal)
		}

		list = append(list, inv)
	}

	if err := rows.Err(); err != nil { //coverage:ignore pgx reports here a stream broken mid-rows, which no test can break
		return nil, apperror.Wrap(err, account.ErrInternal)
	}

	return list, nil
}

// RegisterWithInvite creates a local account with the role of the invite and deletes the
// invite, in one transaction: an invite never creates two accounts, and nothing records who
// invited whom.
func (s *Storage) RegisterWithInvite(ctx context.Context, codeHash []byte, email, username, passHash string) (err error) {
	tx, err := s.client.Begin(ctx)
	if err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	var (
		inviteID int64
		role     int32
	)

	q := `SELECT id, role FROM invites
		WHERE code_hash = $1 AND expires_at > CURRENT_TIMESTAMP
		FOR UPDATE`
	if err = tx.QueryRow(ctx, q, codeHash).Scan(&inviteID, &role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return account.ErrInviteInvalid
		}

		return apperror.Wrap(err, account.ErrInternal)
	}

	lookup, sealed, err := s.emails.Seal(email)
	if err != nil { //coverage:ignore Seal fails only on crypto/rand
		return apperror.Wrap(err, account.ErrInternal)
	}

	var userID int64

	q = `INSERT INTO users (email_hmac, email_enc, username, pass_hash, provider, role) VALUES ($1, $2, $3, $4, 'local', $5) RETURNING id`
	if err = tx.QueryRow(ctx, q, lookup, sealed, username, passHash, role).Scan(&userID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if strings.Contains(pgErr.Message, "username") {
				return account.ErrUsenameAlreadyExists
			}

			return account.ErrEmailAlreadyExists
		}

		return apperror.Wrap(err, account.ErrInternal)
	}

	if _, err = tx.Exec(ctx, `DELETE FROM invites WHERE id = $1`, inviteID); err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	if err = tx.Commit(ctx); err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}

// SetRole gives the user with the email the role.
func (s *Storage) SetRole(ctx context.Context, email string, role int32) error {
	tag, err := s.client.Exec(ctx, `UPDATE users SET role = $1 WHERE email_hmac = $2`, role, s.emails.Lookup(email))
	if err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	if tag.RowsAffected() == 0 {
		return account.ErrUserNotFound
	}

	return nil
}

// Users are all the users, by id, their emails opened.
func (s *Storage) Users(ctx context.Context) ([]account.User, error) {
	return s.users(ctx, `SELECT `+userColumns+` FROM users ORDER BY id`)
}

// UsersAfter is a page of users: no more than limit, with ids above afterID, by id.
func (s *Storage) UsersAfter(ctx context.Context, afterID int64, limit int) ([]account.User, error) {
	return s.users(ctx, `SELECT `+userColumns+` FROM users WHERE id > $1 ORDER BY id LIMIT $2`, afterID, limit)
}

// users reads the users the query selects.
func (s *Storage) users(ctx context.Context, q string, args ...any) ([]account.User, error) {
	rows, err := s.client.Query(ctx, q, args...)
	if err != nil {
		return nil, apperror.Wrap(err, account.ErrInternal)
	}
	defer rows.Close()

	var users []account.User

	for rows.Next() {
		user, err := s.scanUser(rows)
		if errors.Is(err, account.ErrEmailUnreadable) {
			// One such user must not hide the others.
			slog.Default().WarnContext(ctx, "a user's email does not open; listed without it",
				slog.String("op", "storage.postgres.Users"), slog.Int64("id", user.ID))

			err = nil
		}

		if err != nil { //coverage:ignore scanUser fails only as the row's stream does, reported by rows.Err
			return nil, apperror.Wrap(err, account.ErrInternal)
		}

		users = append(users, user)
	}

	if err := rows.Err(); err != nil { //coverage:ignore pgx reports here a stream broken mid-rows, which no test can break
		return nil, apperror.Wrap(err, account.ErrInternal)
	}

	return users, nil
}

// SetSteamID links the user's Steam account, or unlinks it with 0. The id is kept as
// an email is: an HMAC to keep it to one user and the id sealed. A Steam account another user
// has is ErrSteamAlreadyLinked.
func (s *Storage) SetSteamID(ctx context.Context, userID int64, steamID uint64) error {
	var lookup, sealed []byte

	if steamID != 0 {
		var err error
		if lookup, sealed, err = s.emails.Seal(steamLookupPrefix + strconv.FormatUint(steamID, 10)); err != nil { //coverage:ignore Seal fails only on crypto/rand
			return apperror.Wrap(err, account.ErrInternal)
		}
	}

	tag, err := s.client.Exec(ctx, `UPDATE users SET steam_id_hmac = $1, steam_id_enc = $2 WHERE id = $3`, lookup, sealed, userID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return account.ErrSteamAlreadyLinked
		}

		return apperror.Wrap(err, account.ErrInternal)
	}

	if tag.RowsAffected() == 0 {
		return account.ErrUserNotFound
	}

	return nil
}

// pgErrorFields are the fields of a Postgres error, for the log only: its detail can hold the
// row's values, and its names the schema's.
func pgErrorFields(pgErr *pgconn.PgError) apperror.ErrorFields {
	return apperror.ErrorFields{
		"message":  pgErr.Message,
		"detail":   pgErr.Detail,
		"where":    pgErr.Where,
		"code":     pgErr.Code,
		"sqlState": pgErr.SQLState(),
	}
}

// userWriteError is the error of a failed write of a user: a taken username or email, or an
// internal error with the Postgres error's fields.
func userWriteError(err error) error {
	pgErr := &pgconn.PgError{}
	if !errors.As(err, &pgErr) {
		return apperror.Wrap(err, account.ErrInternal)
	}

	if pgErr.Code != "23505" {
		return apperror.Wrap(err, account.ErrInternal).AddLogFields(pgErrorFields(pgErr))
	}

	if strings.Contains(pgErr.Message, "username") {
		return account.ErrUsenameAlreadyExists
	}

	return account.ErrEmailAlreadyExists
}
