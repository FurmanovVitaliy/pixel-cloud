package redis

import (
	"context"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
)

type localClientConn struct {
	cancel            context.CancelFunc
	stopSub           func()
	stationToClientCh chan *stations.WebRTCSignalingMessage
	wg                sync.WaitGroup
	closeOnce         sync.Once
}

func (c *localClientConn) close() {
	c.closeOnce.Do(func() {
		if c.cancel != nil {
			c.cancel()
		}

		if c.stopSub != nil {
			c.stopSub()
		}

		c.wg.Wait()
		close(c.stationToClientCh)
	})
}

// PlaySessionRouter implements play.SessionRouter over Redis state and Redis Pub/Sub.
type PlaySessionRouter struct {
	store       *PlaySessionStore
	bus         *SignalingBus
	idleTimeout time.Duration
	onClosed    func(stations.ClosedSession)
	clients     sync.Map // sessionID -> *localClientConn
}

// NewPlaySessionRouter creates a Redis-backed SessionRouter for multi-instance hub.
func NewPlaySessionRouter(
	store *PlaySessionStore,
	bus *SignalingBus,
	idleTimeout time.Duration,
	onClosed func(stations.ClosedSession),
) *PlaySessionRouter {
	return &PlaySessionRouter{
		store:       store,
		bus:         bus,
		idleTimeout: idleTimeout,
		onClosed:    onClosed,
	}
}

// CreateSession persists a new play session in Redis.
func (r *PlaySessionRouter) CreateSession(ctx context.Context, sessionID, stationName string, ownerID int64, gameID, loginSession string, hostID int64) error {
	return r.store.CreateSession(ctx, PlaySessionRecord{
		SessionID:    sessionID,
		StationName:  stationName,
		OwnerID:      ownerID,
		GameID:       gameID,
		LoginSession: loginSession,
		HostID:       hostID,
		CreatedAt:    time.Now(),
	}, r.idleTimeout)
}

// GetSession returns the session metadata by ID.
func (r *PlaySessionRouter) GetSession(ctx context.Context, sessionID string) (play.SessionInfo, error) {
	rec, err := r.store.GetSession(ctx, sessionID)
	if err != nil {
		return play.SessionInfo{}, err
	}

	return recordToSessionInfo(&rec), nil
}

// FindByOwner returns the active session owned by ownerID, if any.
func (r *PlaySessionRouter) FindByOwner(ctx context.Context, ownerID int64) (play.SessionInfo, bool, error) {
	rec, ok, err := r.store.FindByOwner(ctx, ownerID)
	if err != nil || !ok {
		return play.SessionInfo{}, false, err
	}

	return recordToSessionInfo(&rec), true, nil
}

// ListSessions returns all active play sessions.
func (r *PlaySessionRouter) ListSessions(ctx context.Context) ([]play.SessionInfo, error) {
	recs, err := r.store.ListSessions(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]play.SessionInfo, len(recs))
	for i := range recs {
		out[i] = recordToSessionInfo(&recs[i])
	}

	return out, nil
}

// SetLoginSession updates the login session ID recorded on the play session.
func (r *PlaySessionRouter) SetLoginSession(ctx context.Context, sessionID, login string) error {
	return r.store.SetLoginSession(ctx, sessionID, login)
}

// AttachClient subscribes the local process to the session's signaling channel and marks it attached.
func (r *PlaySessionRouter) AttachClient(ctx context.Context, sessionID string) (*play.WebRTCSignalingStream, error) {
	existing, err := r.store.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	if existing.Attached {
		return nil, stations.ErrClientAlreadyAttached
	}

	rec, err := r.store.AttachClient(ctx, sessionID)
	if err != nil { //coverage:ignore Redis failing between two calls of one operation
		return nil, err
	}

	subCtx, cancel := context.WithCancel(context.Background())
	clientToStationCh := make(chan *stations.WebRTCSignalingMessage, 100)
	stationToClientCh := make(chan *stations.WebRTCSignalingMessage, 100)

	stopSub := r.bus.SubscribeClient(subCtx, sessionID, stationToClientCh)
	conn := &localClientConn{
		cancel:            cancel,
		stopSub:           stopSub,
		stationToClientCh: stationToClientCh,
	}

	if prev, loaded := r.clients.Swap(sessionID, conn); loaded { //coverage:ignore defensive swap for stale local conn
		prev.(*localClientConn).close() //nolint:errcheck,forcetypeassert // clients holds only *localClientConn
	}

	conn.wg.Go(func() {
		for {
			select {
			case <-subCtx.Done():
				return
			case msg, ok := <-clientToStationCh:
				if !ok { //coverage:ignore channel closed by caller
					return
				}

				if msg.StationName == "" {
					msg.StationName = rec.StationName
				}

				pubCtx, pubCancel := context.WithTimeout(subCtx, 5*time.Second)
				_ = r.bus.PublishToStation(pubCtx, msg)

				pubCancel()
			}
		}
	})

	return &play.WebRTCSignalingStream{
		SessionID:         rec.SessionID,
		StationName:       rec.StationName,
		ClientToStationCh: clientToStationCh,
		StationToClientCh: stationToClientCh,
	}, nil
}

// DetachClient closes the local client subscription and marks the session paused in Redis.
func (r *PlaySessionRouter) DetachClient(ctx context.Context, sessionID string) error {
	if val, ok := r.clients.LoadAndDelete(sessionID); ok { //coverage:ignore closes local conn if still attached
		val.(*localClientConn).close() //nolint:errcheck,forcetypeassert // clients holds only *localClientConn
	}

	return r.store.DetachClient(ctx, sessionID, r.idleTimeout)
}

// CloseSession closes the local client stream and removes the session from Redis.
func (r *PlaySessionRouter) CloseSession(ctx context.Context, sessionID string) error {
	if val, ok := r.clients.LoadAndDelete(sessionID); ok { //coverage:ignore closes local conn if still attached
		val.(*localClientConn).close() //nolint:errcheck,forcetypeassert // clients holds only *localClientConn
	}

	closed, ok, err := r.store.CloseSession(ctx, sessionID)
	if err != nil {
		return err
	}

	if ok && r.onClosed != nil {
		go r.onClosed(closed)
	}

	return nil
}

// CloseStationSessions closes all active sessions bound to stationName.
func (r *PlaySessionRouter) CloseStationSessions(ctx context.Context, stationName string) error {
	closedList, err := r.store.CloseStationSessions(ctx, stationName)
	if err != nil {
		return err
	}

	if r.onClosed != nil {
		for _, closed := range closedList {
			go r.onClosed(closed)
		}
	}

	return nil
}

// SweepExpired closes detached sessions whose idle timeout has passed.
func (r *PlaySessionRouter) SweepExpired(ctx context.Context) error {
	closedList, err := r.store.CloseExpiredSessions(ctx, time.Now())
	if err != nil {
		return err
	}

	if r.onClosed != nil {
		for _, closed := range closedList {
			go r.onClosed(closed)
		}
	}

	return nil
}

// RouteToClient publishes a signaling message to the player's Redis channel.
func (r *PlaySessionRouter) RouteToClient(ctx context.Context, msg *stations.WebRTCSignalingMessage) error {
	return r.bus.PublishToClient(ctx, msg)
}

// RouteToStation resolves the session's station and publishes the message to its Redis channel.
func (r *PlaySessionRouter) RouteToStation(ctx context.Context, msg *stations.WebRTCSignalingMessage) error {
	rec, err := r.store.GetSession(ctx, msg.SessionID)
	if err != nil {
		return err
	}

	msg.StationName = rec.StationName

	return r.bus.PublishToStation(ctx, msg)
}

func recordToSessionInfo(rec *PlaySessionRecord) play.SessionInfo {
	return play.SessionInfo{
		SessionID:    rec.SessionID,
		StationName:  rec.StationName,
		OwnerID:      rec.OwnerID,
		GameID:       rec.GameID,
		LoginSession: rec.LoginSession,
		Attached:     rec.Attached,
		CreatedAt:    rec.CreatedAt,
	}
}
