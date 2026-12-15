// Package hubadmin is the gRPC client adapter for the hub's admin API over mTLS/SSH forward.
//
// Boundaries: translates protobuf admin responses into owner types; connection dialing lives in ownerdir.
// Invariants: uses HubAdmin port 44048 and socket hub-admin.sock unless devAddr is set in settings.
// Errors: returns gRPC or dial errors directly.
// Concurrency: safe for concurrent RPC calls; Close shuts down the underlying gRPC connection and SSH forward.
package hubadmin

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
)

const hubAdminPort = 44048

// Enrollment states of a station that came from an account page.
const (
	EnrollPending  = "pending"
	EnrollAccepted = "accepted"
	EnrollBanned   = "banned"
)

// Enrolled is a station that came from an account page, as the hub keeps it.
type Enrolled struct {
	ID          string
	Name        string
	UserID      int64
	Username    string
	WireGuard   string
	IP          string
	EnrolledAt  time.Time
	State       string
	Address     string
	Identity    string
	Fingerprint string
	StationCert []byte
}

// LiveStation is a station registered with the hub, as the hub sees it.
type LiveStation struct {
	Name           string
	Address        string
	ConnectedSince time.Time
	CPU, Memory    float32
	GPU, Network   float32
	PlayerSlots    uint32
	Games          uint32
	Available      bool
	Connected      bool
	Versions       map[string]string
	Problems       []string
}

// VersionsLine returns the station's versions in one line, sorted by name.
func (l LiveStation) VersionsLine() string {
	names := slices.Sorted(maps.Keys(l.Versions))

	parts := make([]string, 0, len(names))
	for _, n := range names {
		parts = append(parts, n+" "+l.Versions[n])
	}

	return strings.Join(parts, " · ")
}

// PlaySession is an open play session.
type PlaySession struct {
	ID              string
	PlayerID        int64
	GameID          string
	GameName        string
	Station         string
	PlayerConnected bool
	Started         time.Time
}

// SavesVersion is a copy of a player's data the hub keeps.
type SavesVersion struct {
	Version int64
	Stored  time.Time
	Size    int64
}

// SessionReport is a station's report of a failed session.
type SessionReport struct {
	ID        string
	Station   string
	SessionID string
	Game      string
	Reason    string
	ExitCode  int32
	At        time.Time
	Ran       time.Duration
	Detail    string
	Versions  map[string]string
	Files     []ReportFile
}

// ReportFile is the end of one log of the session.
type ReportFile struct {
	Name string
	Tail string
}

// Client is the hub's admin API client.
type Client struct {
	ownerdir.AdminConn
	client pb.HubAdminClient
}

// Dial connects to the hub's admin listener via d.
func Dial(_ context.Context, d *ownerdir.Dir) (*Client, error) {
	settings, err := d.Settings()
	if err != nil {
		return nil, err
	}

	c, err := d.DialAdmin(hubAdminPort, settings.HubAdmin, "hub-admin.sock")
	if err != nil {
		return nil, err
	}

	return &Client{AdminConn: c, client: pb.NewHubAdminClient(c.Conn)}, nil
}

// Enrolled lists the stations that came from the account pages.
func (h *Client) Enrolled(ctx context.Context) ([]Enrolled, error) {
	res, err := h.client.ListEnrolled(ctx, &pb.ListEnrolledRequest{})
	if err != nil {
		return nil, err
	}

	var out []Enrolled
	for _, s := range res.GetStations() {
		out = append(out, Enrolled{
			ID: s.GetId(), Name: s.GetName(), UserID: s.GetUserId(), Username: s.GetUsername(),
			WireGuard: s.GetWireguardKey(), IP: s.GetIp(), EnrolledAt: time.Unix(s.GetEnrolledAt(), 0),
			State: s.GetState(), Address: s.GetAddress(),
			Identity: s.GetIdentityKey(), Fingerprint: s.GetDtlsFingerprint(), StationCert: s.GetStationCert(),
		})
	}

	return out, nil
}

// AcceptStation tells the hub the station is let in.
func (h *Client) AcceptStation(ctx context.Context, id string, a ownerdir.Admission) error {
	_, err := h.client.AcceptStation(ctx, &pb.AcceptStationRequest{
		Id: id, Address: a.Address, Endpoint: a.Endpoint, ServerKey: a.ServerKey,
		HubTarget: a.HubTarget, HubCa: a.HubCA, Image: a.Image, StationCert: a.StationCert,
	})

	return err
}

// CertifyStation gives the hub a new certificate of an accepted station.
func (h *Client) CertifyStation(ctx context.Context, id string, cert []byte) error {
	_, err := h.client.CertifyStation(ctx, &pb.CertifyStationRequest{Id: id, StationCert: cert})
	return err
}

// BanStation tells the hub the station is banned.
func (h *Client) BanStation(ctx context.Context, id string) error {
	_, err := h.client.BanStation(ctx, &pb.BanStationRequest{Id: id})
	return err
}

// ForgetStation removes a banned station's record in the hub.
func (h *Client) ForgetStation(ctx context.Context, id string) error {
	_, err := h.client.ForgetStation(ctx, &pb.ForgetStationRequest{Id: id})
	return err
}

// DeleteSaves removes the player's copy the hub keeps.
func (h *Client) DeleteSaves(ctx context.Context, playerID int64) error {
	_, err := h.client.DeleteSaves(ctx, &pb.DeleteSavesRequest{PlayerId: playerID})
	return err
}

// SavesVersions lists the player's copies in the hub, the newest first.
func (h *Client) SavesVersions(ctx context.Context, playerID int64) ([]SavesVersion, error) {
	res, err := h.client.ListSaves(ctx, &pb.ListSavesRequest{PlayerId: playerID})
	if err != nil {
		return nil, err
	}

	var versions []SavesVersion
	for _, v := range res.GetVersions() {
		versions = append(versions, SavesVersion{Version: v.GetVersion(), Stored: time.Unix(0, v.GetVersion()), Size: v.GetSize()})
	}

	return versions, nil
}

// RestoreSaves makes an older copy of the player's data the newest again and returns its new version.
func (h *Client) RestoreSaves(ctx context.Context, playerID, version int64) (int64, error) {
	res, err := h.client.RestoreSaves(ctx, &pb.RestoreSavesRequest{PlayerId: playerID, Version: version})
	if err != nil {
		return 0, err
	}

	return res.GetVersion(), nil
}

// Stations lists all stations with their live stats.
func (h *Client) Stations(ctx context.Context) ([]LiveStation, error) {
	res, err := h.client.ListStations(ctx, &pb.ListStationsRequest{})
	if err != nil {
		return nil, err
	}

	var stations []LiveStation
	for _, s := range res.GetStations() {
		stations = append(stations, LiveStation{
			Name: s.GetName(), Address: s.GetAddress(), ConnectedSince: time.Unix(s.GetConnectedSince(), 0),
			CPU: s.GetCpu(), Memory: s.GetMemory(), GPU: s.GetGpu(), Network: s.GetNetwork(),
			PlayerSlots: s.GetPlayerSlots(), Games: s.GetGames(), Available: s.GetAvailable(), Connected: s.GetConnected(),
			Versions: s.GetVersions(), Problems: s.GetProblems(),
		})
	}

	return stations, nil
}

// PlaySessions lists all active play sessions.
func (h *Client) PlaySessions(ctx context.Context) ([]PlaySession, error) {
	res, err := h.client.ListPlaySessions(ctx, &pb.ListPlaySessionsRequest{})
	if err != nil {
		return nil, err
	}

	var sessions []PlaySession
	for _, s := range res.GetSessions() {
		sessions = append(sessions, PlaySession{
			ID: s.GetId(), PlayerID: s.GetPlayerId(), GameID: s.GetGameId(), GameName: s.GetGameName(),
			Station: s.GetStation(), PlayerConnected: s.GetPlayerConnected(), Started: time.Unix(s.GetStarted(), 0),
		})
	}

	return sessions, nil
}

// StopPlaySession stops a play session by its ID.
func (h *Client) StopPlaySession(ctx context.Context, id string) error {
	_, err := h.client.StopPlaySession(ctx, &pb.StopPlaySessionRequest{Id: id})
	return err
}

func reportOf(e *pb.SessionReportEntry) SessionReport {
	return SessionReport{
		ID: e.GetId(), Station: e.GetStation(), SessionID: e.GetSessionId(), Game: e.GetGame(), Reason: e.GetReason(),
		ExitCode: e.GetExitCode(), At: time.Unix(e.GetAt(), 0), Ran: time.Duration(e.GetRanMs()) * time.Millisecond,
	}
}

// SessionReports lists the stations' reports of failed sessions, the newest first.
func (h *Client) SessionReports(ctx context.Context) ([]SessionReport, error) {
	res, err := h.client.ListSessionReports(ctx, &pb.ListSessionReportsRequest{})
	if err != nil {
		return nil, err
	}

	var out []SessionReport
	for _, e := range res.GetReports() {
		out = append(out, reportOf(e))
	}

	return out, nil
}

// SessionReport gives one report with the ends of its logs.
func (h *Client) SessionReport(ctx context.Context, id string) (SessionReport, error) {
	res, err := h.client.GetSessionReport(ctx, &pb.GetSessionReportRequest{Id: id})
	if err != nil {
		return SessionReport{}, err
	}

	r := reportOf(res.GetEntry())
	r.Detail, r.Versions = res.GetDetail(), res.GetVersions()

	for _, f := range res.GetFiles() {
		r.Files = append(r.Files, ReportFile{Name: f.GetName(), Tail: string(f.GetTail())})
	}

	return r, nil
}
