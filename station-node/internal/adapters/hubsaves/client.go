package hubsaves

import (
	"context"
	"errors"
	"io"

	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// chunkSize is the size of the pieces a copy is streamed in.
const chunkSize = 256 << 10

// Client implements saves.Hub.
type Client struct {
	hub pb.StationNodeHubClient
	// station returns the station's current name at the hub: the hub lets only the station it
	// chose for a player exchange the player's data.
	station func() string
}

// stationNameKey is the metadata the station names itself with; the hub reads the same key.
const stationNameKey = "x-station-name"

// New creates the hub saves client over the connection.
func New(conn grpc.ClientConnInterface, station func() string) *Client {
	return &Client{hub: pb.NewStationNodeHubClient(conn), station: station}
}

func (c *Client) named(ctx context.Context) context.Context {
	return metadata.AppendToOutgoingContext(ctx, stationNameKey, c.station())
}

// Put streams the copy read from r; the first chunk names the user and the archive version the
// copy is sealed as.
func (c *Client) Put(ctx context.Context, user string, archiveVersion uint64, r io.Reader) (int64, error) {
	stream, err := c.hub.PutSaves(c.named(ctx))
	if err != nil {
		return 0, err
	}

	buf := make([]byte, chunkSize)
	first := true

	for {
		n, readErr := io.ReadFull(r, buf)
		if n > 0 || first {
			chunk := &pb.SavesChunk{Data: buf[:n]}
			if first {
				chunk.User, chunk.ArchiveVersion, first = user, archiveVersion, false
			}

			if sendErr := stream.Send(chunk); sendErr != nil {
				// The hub ended the stream; its reason comes with CloseAndRecv.
				break
			}
		}

		if errors.Is(readErr, io.EOF) || errors.Is(readErr, io.ErrUnexpectedEOF) {
			break
		}

		if readErr != nil {
			return 0, readErr
		}
	}

	stored, err := stream.CloseAndRecv()
	if err != nil {
		return 0, err
	}

	return stored.GetVersion(), nil
}

// Get writes the hub's copy to w unless the station has it already; the first chunk tells the
// archive version the copy is sealed as.
func (c *Client) Get(ctx context.Context, user string, have int64, w io.Writer) (int64, uint64, bool, error) {
	stream, err := c.hub.GetSaves(c.named(ctx), &pb.SavesRequest{User: user, HaveVersion: have})
	if err != nil {
		return 0, 0, false, err
	}

	first, err := stream.Recv()
	if err != nil {
		return 0, 0, false, err
	}

	if first.GetUpToDate() {
		return first.GetVersion(), 0, true, nil
	}

	if _, err := w.Write(first.GetData()); err != nil {
		return 0, 0, false, err
	}

	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return first.GetVersion(), first.GetArchiveVersion(), false, nil
		}

		if err != nil {
			return 0, 0, false, err
		}

		if _, err := w.Write(chunk.GetData()); err != nil {
			return 0, 0, false, err
		}
	}
}
