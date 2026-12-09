package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
	"github.com/go-redis/redis/v8"
)

// Storage is the sessions and short-lived records in Redis.
type Storage struct {
	client redisClient.RedisClient
}

// New creates the session storage over the Redis client.
func New(client redisClient.RedisClient) *Storage {
	return &Storage{client: client}
}

// Sessions are found through two index entries instead of scanning the keyspace:
// a set of the session keys of each user and the key of each session by its id.
// Index entries of expired sessions are dropped when they are read.

func sessionKey(key account.SessionKey) string {
	return fmt.Sprintf("server_session:app_id:%d:user_id:%d:session_id:%s", key.AppID, key.UserID, key.SessionID)
}

func userIndexKey(userID int64) string {
	return fmt.Sprintf("server_session_index:user_id:%d", userID)
}

func sessionIndexKey(sessionID string) string {
	return "server_session_index:session_id:" + sessionID
}

// activityKey holds the last activity of a session apart from its record, so that recording
// activity never rewrites the record and cannot undo a concurrent revocation.
func activityKey(sessionID string) string {
	return "server_session_activity:" + sessionID
}

// deviceNameKey holds a device name learned after the session was opened. It stays
// out of the session record, so writing it cannot undo a concurrent revocation.
func deviceNameKey(sessionID string) string {
	return "server_session_device:" + sessionID
}

// Create saves a session under the key until exp.
func (s *Storage) Create(ctx context.Context, key account.SessionKey, appName, device, country, refreshHash, refreshSecret string, exp time.Time) error {
	const op = "redis.Storage.Create"

	log := slog.Default().With(
		slog.String("operation", op),
	)

	now := time.Now().UTC()
	session := account.Session{
		ID:            key.SessionID,
		UserID:        key.UserID,
		AppID:         key.AppID,
		AppName:       appName,
		RefreshToken:  refreshHash,
		RefreshSecret: refreshSecret,
		Status:        0,
		Device:        device,
		Country:       country,
		CreatedAt:     now,
		UpdatedAt:     &now,
	}

	//nolint:gosec // G117: the session is stored in Redis with its refresh token by design
	data, err := json.Marshal(session)
	if err != nil { //coverage:ignore a struct of strings, numbers and times always marshals
		log.ErrorContext(ctx, "failed to marshal session", slog.Any("error", err))
		return apperror.Wrap(err, account.ErrInternal)
	}

	full := sessionKey(key)
	index := userIndexKey(key.UserID)
	ttl := time.Until(exp)

	// The record and both index entries at once: a session never exists unindexed. The user's
	// index lives as long as their longest session (EXPIRE GT only lengthens it), so a user who
	// never comes back leaves nothing behind.
	_, err = s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, full, string(data), ttl)
		pipe.SAdd(ctx, index, full)
		pipe.Do(ctx, "EXPIRE", index, int64(ttl.Seconds())+1, "GT")
		pipe.Do(ctx, "EXPIRE", index, int64(ttl.Seconds())+1, "NX")
		pipe.Set(ctx, sessionIndexKey(key.SessionID), full, ttl)

		return nil
	})
	if err != nil {
		log.ErrorContext(ctx, "failed to store the session", slog.Any("error", err))
		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}

// GetByID returns the session with the full key.
func (s *Storage) GetByID(ctx context.Context, key account.SessionKey) (account.Session, error) {
	const op = "redis.Storage.GetByID"

	log := slog.Default().With(
		slog.String("operation", op),
	)
	if key.AppID == 0 {
		log.WarnContext(ctx, "app_id not specified")
		return account.Session{}, account.ErrAppIDNotSpecified
	}

	return s.load(ctx, sessionKey(key))
}

// GetBySessionID returns the session with the id, whoever owns it.
func (s *Storage) GetBySessionID(ctx context.Context, sessionID string) (account.Session, error) {
	full, err := s.client.Get(ctx, sessionIndexKey(sessionID))
	if errors.Is(err, redisClient.Nil) {
		return account.Session{}, account.ErrSessionNotFound
	}

	if err != nil {
		return account.Session{}, apperror.Wrap(err, account.ErrInternal)
	}

	return s.load(ctx, full)
}

// GetByParam returns the sessions of key.UserID, limited to key.AppID when it is set. A user
// without live sessions gets an empty result: blocking or listing such a user must go on.
func (s *Storage) GetByParam(ctx context.Context, key account.SessionKey) ([]account.Session, error) {
	const op = "redis.Storage.GetByParam"

	log := slog.Default().With(
		slog.String("operation", op),
	)
	if key.UserID == 0 {
		return nil, apperror.Wrap(fmt.Errorf("%s: user id is required", op), account.ErrInternal)
	}

	index := userIndexKey(key.UserID)

	members, err := s.client.SMembers(ctx, index)
	if err != nil {
		log.ErrorContext(ctx, "failed to read the session index", slog.Any("error", err))
		return nil, apperror.Wrap(err, account.ErrInternal)
	}

	var sessions []account.Session

	for _, full := range members {
		session, err := s.load(ctx, full)
		if errors.Is(err, account.ErrSessionNotFound) {
			if remErr := s.client.SRem(ctx, index, full); remErr != nil {
				log.WarnContext(ctx, "failed to drop an expired session from the index", slog.Any("error", remErr))
			}

			continue
		}

		if err != nil {
			return nil, err
		}

		if key.AppID != 0 && session.AppID != key.AppID {
			continue
		}

		sessions = append(sessions, session)
	}

	return sessions, nil
}

// Revoke marks the session as revoked; the record stays for 5 more minutes.
func (s *Storage) Revoke(ctx context.Context, sessionID string) error {
	const op = "redis.Storage.Revoke"

	log := slog.Default().With(
		slog.String("operation", op),
		slog.String("session_id", sessionID),
	)

	err := s.update(ctx, sessionID, 5*time.Minute, func(session *account.Session) {
		session.Status = 2
	})
	if err != nil {
		return err
	}

	if delErr := s.client.Del(ctx, deviceNameKey(sessionID)); delErr != nil {
		log.WarnContext(ctx, "failed to drop the learned device name", slog.Any("error", delErr))
	}

	log.DebugContext(ctx, "session successfully revoked")

	return nil
}

// Touch records activity of the session. It writes only the activity key, with one SET,
// and never the session record: a revocation running at the same time stays in force.
func (s *Storage) Touch(ctx context.Context, sessionID string) error {
	full, err := s.client.Get(ctx, sessionIndexKey(sessionID))
	if errors.Is(err, redisClient.Nil) {
		return account.ErrSessionNotFound
	}

	if err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	ttl, err := s.client.TTL(ctx, full)
	if err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	if ttl <= 0 {
		return account.ErrSessionNotFound
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	if err := s.client.Set(ctx, activityKey(sessionID), now, ttl); err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}

// NameDevice records a device name learned after the session was opened. A revoked
// session is left as it is. The name is a separate key, so this does not rewrite the
// session record.
func (s *Storage) NameDevice(ctx context.Context, sessionID, device string) error {
	if device == "" {
		return nil
	}

	full, err := s.client.Get(ctx, sessionIndexKey(sessionID))
	if errors.Is(err, redisClient.Nil) {
		return account.ErrSessionNotFound
	}

	if err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	session, err := s.load(ctx, full)
	if err != nil {
		return err
	}

	if session.Status != 0 || session.Device == device {
		return nil
	}

	ttl, err := s.client.TTL(ctx, full)
	if err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	if ttl <= 0 {
		return account.ErrSessionNotFound
	}

	if err := s.client.Set(ctx, deviceNameKey(sessionID), device, ttl); err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}

// update changes the session record with the id, stamps updated_at and sets its time to live.
func (s *Storage) update(ctx context.Context, sessionID string, ttl time.Duration, change func(*account.Session)) error {
	full, err := s.client.Get(ctx, sessionIndexKey(sessionID))
	if errors.Is(err, redisClient.Nil) {
		return account.ErrSessionNotFound
	}

	if err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	session, err := s.load(ctx, full)
	if err != nil {
		return err
	}

	change(&session)

	now := time.Now().UTC()
	session.UpdatedAt = &now

	//nolint:gosec // G117: the session is stored in Redis with its refresh token by design
	data, err := json.Marshal(session)
	if err != nil { //coverage:ignore a struct of strings, numbers and times always marshals
		return apperror.Wrap(err, account.ErrInternal)
	}

	if err := s.client.Set(ctx, full, string(data), ttl); err != nil {
		return apperror.Wrap(err, account.ErrInternal)
	}

	return nil
}

// load reads the session stored under the full key.
func (s *Storage) load(ctx context.Context, full string) (account.Session, error) {
	data, err := s.client.Get(ctx, full)
	if errors.Is(err, redisClient.Nil) {
		return account.Session{}, account.ErrSessionNotFound
	}

	if err != nil {
		return account.Session{}, apperror.Wrap(err, account.ErrInternal)
	}

	var session account.Session
	if unmarshalErr := json.Unmarshal([]byte(data), &session); unmarshalErr != nil {
		return account.Session{}, apperror.Wrap(unmarshalErr, account.ErrInternal)
	}

	// A name learned on a later refresh overrides the one stored at login.
	name, err := s.client.Get(ctx, deviceNameKey(session.ID))
	if err != nil && !errors.Is(err, redisClient.Nil) {
		return account.Session{}, apperror.Wrap(err, account.ErrInternal)
	}

	if name != "" {
		session.Device = name
	}

	// The last activity, when newer than the record, comes from the activity key.
	activity, err := s.client.Get(ctx, activityKey(session.ID))
	if err != nil && !errors.Is(err, redisClient.Nil) {
		return account.Session{}, apperror.Wrap(err, account.ErrInternal)
	}

	if err == nil {
		if at, parseErr := time.Parse(time.RFC3339Nano, activity); parseErr == nil &&
			(session.UpdatedAt == nil || at.After(*session.UpdatedAt)) {
			session.UpdatedAt = &at
		}
	}

	return session, nil
}

// SaveOAuthSession saves the OAuth session of the provider and state.
func (s *Storage) SaveOAuthSession(ctx context.Context, appID int32, provider, session, state string) error {
	const op = "redis.Storage.SaveOAuthSession"

	// Neither the state nor the session goes to the log: either finishes the login.
	log := slog.Default().With(
		slog.String("operation", op),
		slog.Int("app_id", int(appID)),
		slog.String("provider", provider),
	)

	key := fmt.Sprintf("oauth_session:%s:%s", provider, state)

	oauthSession := account.OAuthSession{
		Session: session,
		AppID:   appID,
	}

	data, err := json.Marshal(oauthSession)
	if err != nil { //coverage:ignore a struct of strings always marshals
		log.ErrorContext(ctx, "failed to marshal OAuth session", slog.Any("error", err))
		return apperror.Wrap(err, account.ErrInternal)
	}

	err = s.client.Set(ctx, key, data, 5*time.Minute)
	if err != nil {
		log.ErrorContext(ctx, "failed to save OAuth session", slog.Any("error", err))
		return apperror.Wrap(err, account.ErrInternal)
	}

	log.DebugContext(ctx, "OAuth session saved")

	return nil
}

// GetOAuthSession returns the OAuth session of the provider and state and deletes it, in one
// transaction: of two callbacks with the same state only one gets the session. An unknown, expired
// or used state is account.ErrSessionNotFound.
func (s *Storage) GetOAuthSession(ctx context.Context, provider, state string) (account.OAuthSession, error) {
	const op = "redis.Storage.GetOAuthSession"

	log := slog.Default().With(
		slog.String("operation", op),
		slog.String("provider", provider),
	)

	key := fmt.Sprintf("oauth_session:%s:%s", provider, state)

	var get *redis.StringCmd

	_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		get = pipe.Get(ctx, key)
		pipe.Del(ctx, key)

		return nil
	})
	if errors.Is(err, redisClient.Nil) {
		return account.OAuthSession{}, account.ErrSessionNotFound
	}

	if err != nil {
		log.ErrorContext(ctx, "failed to take OAuth session", slog.Any("error", err))
		return account.OAuthSession{}, apperror.Wrap(err, account.ErrInternal)
	}

	var oauthSession account.OAuthSession

	if err := json.Unmarshal([]byte(get.Val()), &oauthSession); err != nil {
		log.ErrorContext(ctx, "failed to unmarshal OAuth session", slog.Any("error", err))
		return account.OAuthSession{}, apperror.Wrap(err, account.ErrInternal)
	}

	return oauthSession, nil
}
