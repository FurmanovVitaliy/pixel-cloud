package grpcapi

import (
	"log/slog"

	"google.golang.org/grpc"
)

// ServerAPI is the hub's gRPC handlers.
type ServerAPI interface {
	Register(*grpc.Server)
}

// endAttrs are the log attributes of a stream's end: its error, if any. A stream the hub ends
// itself ends with a nil error, and logger.ErrAttr cannot take one.
func endAttrs(err error) []any {
	if err == nil {
		return nil
	}

	return []any{slog.Any("error", err)}
}
