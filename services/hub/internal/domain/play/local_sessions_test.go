package play

import (
	"context"

	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
)

// LocalSessionRouter adapts an in-memory stations.SignalingService to SessionRouter for
// single-instance and unit-test usage.
type LocalSessionRouter struct {
	sig *stations.SignalingService
}

// NewLocalSessionRouter creates an in-memory SessionRouter.
func NewLocalSessionRouter(sig *stations.SignalingService) *LocalSessionRouter {
	return &LocalSessionRouter{sig: sig}
}

// CreateSession creates a local signaling session.
func (r *LocalSessionRouter) CreateSession(ctx context.Context, sessionID, stationName string, ownerID int64, gameID, loginSession string, hostID int64) error {
	stream, err := r.sig.CreateSession(ctx, sessionID, stationName, ownerID, gameID)
	if err != nil {
		return err
	}

	stream.SetLoginSession(loginSession)
	stream.SetHost(hostID)

	return nil
}

// GetSession returns the local session by ID.
func (r *LocalSessionRouter) GetSession(_ context.Context, sessionID string) (SessionInfo, error) {
	stream, err := r.sig.GetSession(sessionID)
	if err != nil {
		return SessionInfo{}, err
	}

	return toSessionInfo(stream), nil
}

// FindByOwner returns the local session owned by ownerID, if any.
func (r *LocalSessionRouter) FindByOwner(_ context.Context, ownerID int64) (SessionInfo, bool, error) {
	stream, ok := r.sig.FindByOwner(ownerID)
	if !ok {
		return SessionInfo{}, false, nil
	}

	return toSessionInfo(stream), true, nil
}

// ListSessions returns all local sessions.
func (r *LocalSessionRouter) ListSessions(_ context.Context) ([]SessionInfo, error) {
	streams := r.sig.Sessions()
	out := make([]SessionInfo, len(streams))

	for i, st := range streams {
		out[i] = toSessionInfo(st)
	}

	return out, nil
}

// SetLoginSession sets the login session ID on the local session.
func (r *LocalSessionRouter) SetLoginSession(_ context.Context, sessionID, login string) error {
	stream, err := r.sig.GetSession(sessionID)
	if err != nil {
		return err
	}

	stream.SetLoginSession(login)

	return nil
}

// AttachClient attaches the player's signaling stream to the local session.
func (r *LocalSessionRouter) AttachClient(_ context.Context, sessionID string) (*WebRTCSignalingStream, error) {
	stream, err := r.sig.AttachClient(sessionID)
	if err != nil {
		return nil, err
	}

	_ = r.sig.DropQueuedMessages(sessionID)

	return &WebRTCSignalingStream{
		SessionID:         stream.SessionID,
		StationName:       stream.StationName,
		ClientToStationCh: stream.ClientToStationCh,
		StationToClientCh: stream.StationToClientCh,
	}, nil
}

// DetachClient detaches the player's signaling stream from the local session.
func (r *LocalSessionRouter) DetachClient(_ context.Context, sessionID string) error {
	return r.sig.DetachClient(sessionID)
}

// CloseSession closes the local session.
func (r *LocalSessionRouter) CloseSession(ctx context.Context, sessionID string) error {
	return r.sig.CloseSession(ctx, sessionID)
}

// CloseStationSessions closes all local sessions belonging to stationName.
func (r *LocalSessionRouter) CloseStationSessions(ctx context.Context, stationName string) error {
	r.sig.UnregisterStation(ctx, stationName)
	return nil
}

// SweepExpired is a no-op for local sessions, which expire via per-session timers.
func (r *LocalSessionRouter) SweepExpired(_ context.Context) error {
	return nil
}

// RouteToClient forwards a signaling message to the local player stream.
func (r *LocalSessionRouter) RouteToClient(ctx context.Context, msg *stations.WebRTCSignalingMessage) error {
	return r.sig.RouteToClient(ctx, msg)
}

// RouteToStation forwards a signaling message to the local station stream.
func (r *LocalSessionRouter) RouteToStation(ctx context.Context, msg *stations.WebRTCSignalingMessage) error {
	return r.sig.RouteToStation(ctx, msg)
}

func toSessionInfo(st *stations.SignalingStream) SessionInfo {
	return SessionInfo{
		SessionID:    st.SessionID,
		StationName:  st.StationName,
		OwnerID:      st.OwnerID,
		GameID:       st.GameID,
		LoginSession: st.LoginSession(),
		Attached:     st.ClientAttached(),
		CreatedAt:    st.CreatedAt,
	}
}
