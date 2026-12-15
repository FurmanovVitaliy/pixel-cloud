package hubreports

import (
	"context"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// stationNameKey is the metadata the station names itself with; the hub reads the same key.
const stationNameKey = "x-station-name"

// Client implements sessions.Reporter.
type Client struct {
	hub pb.StationNodeHubClient
	// station returns the station's current name at the hub, which keeps the report under it.
	station func() string
}

// New creates the client over the connection.
func New(conn grpc.ClientConnInterface, station func() string) *Client {
	return &Client{hub: pb.NewStationNodeHubClient(conn), station: station}
}

// Report sends the report.
func (c *Client) Report(ctx context.Context, r sessions.Report) error {
	req := &pb.SessionReport{
		SessionId: r.SessionID, Game: r.Game, Reason: r.Reason, Detail: r.Detail,
		ExitCode: int32(r.ExitCode), RanMs: r.Ran.Milliseconds(), Versions: r.Versions, //nolint:gosec // G115: an exit code
	}
	for _, f := range r.Files {
		req.Files = append(req.Files, &pb.ReportFile{Name: f.Name, Tail: f.Tail})
	}

	_, err := c.hub.PutSessionReport(metadata.AppendToOutgoingContext(ctx, stationNameKey, c.station()), req)

	return err
}
