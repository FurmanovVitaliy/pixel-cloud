package grpcapi

import "google.golang.org/grpc"

// ServerAPI is the server API.
type ServerAPI interface {
	Register(*grpc.Server)
}
