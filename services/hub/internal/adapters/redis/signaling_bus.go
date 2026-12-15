package redis

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"sync"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/go-redis/redis/v8"
)

const (
	playSessionsSetKey = "play:sessions"
	fieldGameID        = "game_id"
)

func playSessionKey(sessionID string) string {
	return "play:session:" + sessionID
}

func playOwnerKey(ownerID int64) string {
	return "play:owner:" + strconv.FormatInt(ownerID, 10)
}

func sigClientChannel(sessionID string) string {
	return "hub:sig:client:" + sessionID
}

func sigStationChannel(stationName string) string {
	return "hub:sig:station:" + stationName
}

// PlaySessionRecord is the Redis-persisted state of an active play session.
type PlaySessionRecord struct {
	SessionID    string
	StationName  string
	OwnerID      int64
	GameID       string
	LoginSession string
	HostID       int64
	CreatedAt    time.Time
	Attached     bool
	AttachedAt   time.Time
	Played       time.Duration
	ExpiresAt    time.Time
}

// PlaySessionStore persists active play sessions in Redis so any hub instance can inspect,
// attach, detach, or close them.
type PlaySessionStore struct {
	client redisClient.RedisClient
}

// NewPlaySessionStore creates a Redis-backed play session store.
func NewPlaySessionStore(client redisClient.RedisClient) *PlaySessionStore {
	return &PlaySessionStore{client: client}
}

// CreateSession stores a new play session and indexes it by ownerID.
func (s *PlaySessionStore) CreateSession(ctx context.Context, rec PlaySessionRecord, idleTimeout time.Duration) error {
	now := time.Now()
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = now
	}

	expiresAt := now.Add(idleTimeout)

	_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.HSet(ctx, playSessionKey(rec.SessionID), map[string]any{
			"session_id":    rec.SessionID,
			"station_name":  rec.StationName,
			"owner_id":      rec.OwnerID,
			fieldGameID:     rec.GameID,
			"login_session": rec.LoginSession,
			"host_id":       rec.HostID,
			"created_at":    rec.CreatedAt.UnixNano(),
			"attached":      "0",
			"attached_at":   "0",
			"played_ns":     int64(rec.Played),
			"expires_at":    expiresAt.UnixNano(),
		})
		pipe.Set(ctx, playOwnerKey(rec.OwnerID), rec.SessionID, 0)
		pipe.SAdd(ctx, playSessionsSetKey, rec.SessionID)

		return nil
	})

	return err
}

// GetSession returns the session by ID, or stations.ErrSignalingStreamNotFound when missing.
func (s *PlaySessionStore) GetSession(ctx context.Context, sessionID string) (PlaySessionRecord, error) {
	fields, err := s.client.HGetAll(ctx, playSessionKey(sessionID))
	if err != nil {
		return PlaySessionRecord{}, err
	}

	if len(fields) == 0 {
		return PlaySessionRecord{}, stations.ErrSignalingStreamNotFound
	}

	return parseSessionRecord(fields), nil
}

// FindByOwner returns the active session of ownerID, if any.
func (s *PlaySessionStore) FindByOwner(ctx context.Context, ownerID int64) (PlaySessionRecord, bool, error) {
	sessionID, err := s.client.Get(ctx, playOwnerKey(ownerID))
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return PlaySessionRecord{}, false, nil
		}

		return PlaySessionRecord{}, false, err
	}

	rec, err := s.GetSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, stations.ErrSignalingStreamNotFound) {
			return PlaySessionRecord{}, false, nil
		}

		return PlaySessionRecord{}, false, err //coverage:ignore Redis failing between two calls of one operation
	}

	return rec, true, nil
}

// ListSessions returns all active play sessions.
func (s *PlaySessionStore) ListSessions(ctx context.Context) ([]PlaySessionRecord, error) {
	ids, err := s.client.SMembers(ctx, playSessionsSetKey)
	if err != nil {
		return nil, err
	}

	if len(ids) == 0 {
		return nil, nil
	}

	pipe := s.client.Pipeline()
	cmds := make(map[string]*redis.StringStringMapCmd, len(ids))

	for _, id := range ids {
		cmds[id] = pipe.HGetAll(ctx, playSessionKey(id))
	}

	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) { //coverage:ignore Redis failing between two calls of one operation
		return nil, err
	}

	out := make([]PlaySessionRecord, 0, len(ids))
	for _, id := range ids {
		fields, err := cmds[id].Result()
		if err != nil || len(fields) == 0 {
			continue
		}

		out = append(out, parseSessionRecord(fields))
	}

	return out, nil
}

// SetLoginSession updates the login session ID on the play session.
func (s *PlaySessionStore) SetLoginSession(ctx context.Context, sessionID, login string) error {
	pipe := s.client.TxPipeline()
	pipe.HSet(ctx, playSessionKey(sessionID), "login_session", login)
	_, err := pipe.Exec(ctx)

	return err
}

// SetHost records who installed the session's station.
func (s *PlaySessionStore) SetHost(ctx context.Context, sessionID string, hostID int64) error {
	pipe := s.client.TxPipeline()
	pipe.HSet(ctx, playSessionKey(sessionID), "host_id", hostID)
	_, err := pipe.Exec(ctx)

	return err
}

// AttachClient marks the session as attached to a player signaling stream.
func (s *PlaySessionStore) AttachClient(ctx context.Context, sessionID string) (PlaySessionRecord, error) {
	rec, err := s.GetSession(ctx, sessionID)
	if err != nil {
		return PlaySessionRecord{}, err
	}

	now := time.Now()
	rec.Attached = true
	rec.AttachedAt = now
	rec.ExpiresAt = time.Time{}

	pipe := s.client.TxPipeline()
	pipe.HSet(ctx, playSessionKey(sessionID), map[string]any{
		"attached":    "1",
		"attached_at": now.UnixNano(),
		"expires_at":  "0",
	})

	if _, err := pipe.Exec(ctx); err != nil { //coverage:ignore Redis failing between two calls of one operation
		return PlaySessionRecord{}, err
	}

	return rec, nil
}

// DetachClient marks the session as paused and sets its idle expiry.
func (s *PlaySessionStore) DetachClient(ctx context.Context, sessionID string, idleTimeout time.Duration) error {
	rec, err := s.GetSession(ctx, sessionID)
	if err != nil {
		return err
	}

	now := time.Now()
	if !rec.AttachedAt.IsZero() {
		rec.Played += now.Sub(rec.AttachedAt)
	}

	expiresAt := now.Add(idleTimeout)

	pipe := s.client.TxPipeline()
	pipe.HSet(ctx, playSessionKey(sessionID), map[string]any{
		"attached":    "0",
		"attached_at": "0",
		"played_ns":   int64(rec.Played),
		"expires_at":  expiresAt.UnixNano(),
	})
	_, err = pipe.Exec(ctx)

	return err
}

// CloseSession atomically claims and removes the session, returning ClosedSession only to the
// first caller that closed it.
func (s *PlaySessionStore) CloseSession(ctx context.Context, sessionID string) (stations.ClosedSession, bool, error) {
	rec, err := s.GetSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, stations.ErrSignalingStreamNotFound) {
			return stations.ClosedSession{}, false, nil
		}

		return stations.ClosedSession{}, false, err
	}

	// Atomically claim the close by removing from the active set first.
	pipe := s.client.Pipeline()
	remCmd := pipe.SRem(ctx, playSessionsSetKey, sessionID)

	if _, execErr := pipe.Exec(ctx); execErr != nil { //coverage:ignore Redis failing between two calls of one operation
		return stations.ClosedSession{}, false, execErr
	}

	if remCmd.Val() == 0 { //coverage:ignore concurrent close won the race
		return stations.ClosedSession{}, false, nil
	}

	_, err = s.client.TxPipelined(ctx, func(p redis.Pipeliner) error {
		p.Del(ctx, playSessionKey(sessionID))
		p.Del(ctx, playOwnerKey(rec.OwnerID))

		return nil
	})
	if err != nil { //coverage:ignore Redis failing between two calls of one operation
		return stations.ClosedSession{}, false, err
	}

	now := time.Now()
	played := rec.Played

	if rec.Attached && !rec.AttachedAt.IsZero() {
		played += now.Sub(rec.AttachedAt)
	}

	return stations.ClosedSession{
		PlayerID: rec.OwnerID,
		HostID:   rec.HostID,
		GameID:   rec.GameID,
		Played:   played,
		EndedAt:  now,
	}, true, nil
}

// CloseStationSessions closes all active sessions bound to stationName.
func (s *PlaySessionStore) CloseStationSessions(ctx context.Context, stationName string) ([]stations.ClosedSession, error) {
	all, err := s.ListSessions(ctx)
	if err != nil {
		return nil, err
	}

	var closed []stations.ClosedSession

	for i := range all {
		if all[i].StationName != stationName {
			continue
		}

		if cs, ok, err := s.CloseSession(ctx, all[i].SessionID); err == nil && ok {
			closed = append(closed, cs)
		}
	}

	return closed, nil
}

// CloseExpiredSessions closes detached sessions whose idle expiry has passed.
func (s *PlaySessionStore) CloseExpiredSessions(ctx context.Context, now time.Time) ([]stations.ClosedSession, error) {
	all, err := s.ListSessions(ctx)
	if err != nil {
		return nil, err
	}

	var closed []stations.ClosedSession

	for i := range all {
		if all[i].Attached || all[i].ExpiresAt.IsZero() || !now.After(all[i].ExpiresAt) {
			continue
		}

		if cs, ok, err := s.CloseSession(ctx, all[i].SessionID); err == nil && ok {
			closed = append(closed, cs)
		}
	}

	return closed, nil
}

func parseSessionRecord(f map[string]string) PlaySessionRecord {
	ownerID, _ := strconv.ParseInt(f["owner_id"], 10, 64)
	hostID, _ := strconv.ParseInt(f["host_id"], 10, 64)
	createdNS, _ := strconv.ParseInt(f["created_at"], 10, 64)
	attachedAtNS, _ := strconv.ParseInt(f["attached_at"], 10, 64)
	playedNS, _ := strconv.ParseInt(f["played_ns"], 10, 64)
	expiresAtNS, _ := strconv.ParseInt(f["expires_at"], 10, 64)

	var attachedAt, expiresAt time.Time
	if attachedAtNS > 0 {
		attachedAt = time.Unix(0, attachedAtNS)
	}

	if expiresAtNS > 0 {
		expiresAt = time.Unix(0, expiresAtNS)
	}

	return PlaySessionRecord{
		SessionID:    f["session_id"],
		StationName:  f["station_name"],
		OwnerID:      ownerID,
		GameID:       f[fieldGameID],
		LoginSession: f["login_session"],
		HostID:       hostID,
		CreatedAt:    time.Unix(0, createdNS),
		Attached:     f["attached"] == "1",
		AttachedAt:   attachedAt,
		Played:       time.Duration(playedNS),
		ExpiresAt:    expiresAt,
	}
}

// SignalingBus routes WebRTC signaling messages between hub instances over Redis Pub/Sub.
type SignalingBus struct {
	log    *slog.Logger
	client redisClient.RedisClient
}

// NewSignalingBus creates a Redis Pub/Sub signaling bus.
func NewSignalingBus(log *slog.Logger, client redisClient.RedisClient) *SignalingBus {
	return &SignalingBus{log: log, client: client}
}

// PublishToClient sends a signaling message to the hub holding the player's stream.
func (b *SignalingBus) PublishToClient(ctx context.Context, msg *stations.WebRTCSignalingMessage) error {
	data, err := json.Marshal(msg)
	if err != nil { //coverage:ignore WebRTCSignalingMessage is plain JSON fields
		return err
	}

	return b.client.Publish(ctx, sigClientChannel(msg.SessionID), string(data))
}

// PublishToStation sends a signaling message to the hub holding the station's stream.
func (b *SignalingBus) PublishToStation(ctx context.Context, msg *stations.WebRTCSignalingMessage) error {
	data, err := json.Marshal(msg)
	if err != nil { //coverage:ignore WebRTCSignalingMessage is plain JSON fields
		return err
	}

	return b.client.Publish(ctx, sigStationChannel(msg.StationName), string(data))
}

// SubscribeClient listens for signaling messages for sessionID and forwards them to out.
func (b *SignalingBus) SubscribeClient(ctx context.Context, sessionID string, out chan<- *stations.WebRTCSignalingMessage) func() {
	return b.subscribe(ctx, sigClientChannel(sessionID), out)
}

// SubscribeStation listens for signaling messages for stationName and forwards them to out.
func (b *SignalingBus) SubscribeStation(ctx context.Context, stationName string, out chan<- *stations.WebRTCSignalingMessage) func() {
	return b.subscribe(ctx, sigStationChannel(stationName), out)
}

func (b *SignalingBus) subscribe(ctx context.Context, channel string, out chan<- *stations.WebRTCSignalingMessage) func() {
	subCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	pubsub := b.client.Subscribe(subCtx, channel)
	_, _ = pubsub.Receive(subCtx)

	var wg sync.WaitGroup

	wg.Go(func() {
		defer func() { _ = pubsub.Close() }()

		ch := pubsub.Channel()

		for {
			select {
			case <-subCtx.Done():
				return
			case raw, ok := <-ch:
				if !ok { //coverage:ignore pubsub channel closed on shutdown
					return
				}

				var msg stations.WebRTCSignalingMessage
				if err := json.Unmarshal([]byte(raw.Payload), &msg); err != nil {
					b.log.WarnContext(subCtx, "invalid signaling message on bus", slog.Any("error", err))
					continue
				}

				select {
				case out <- &msg:
				case <-subCtx.Done(): //coverage:ignore shutdown while receiver blocked
					return
				}
			}
		}
	})

	return func() {
		cancel()

		_ = pubsub.Close()

		wg.Wait()
	}
}
