package gateway

import (
	"context"
	"strings"

	"google.golang.org/grpc/metadata"
)

// Metadata carries the headers a gRPC-gateway request forwards to the backend.
type Metadata struct {
	Authority      string
	Authorization  string
	ContentType    string
	Accept         string
	UserAgent      string
	ForwardedFor   string
	ForwardedHost  string
	Cookies        map[string]string
	GatewayCookies map[string]string
	GatewayAuth    string
}

// IsGatewayRequest reports whether the request arrived through the gRPC-gateway.
func IsGatewayRequest(ctx context.Context) (metadata.MD, bool) {
	md, ok := metadata.FromIncomingContext(ctx)
	if !ok {
		return nil, false
	}

	_, isGateway := md["grpcgateway-user-agent"]

	return md, isGateway
}

// ParseGatewayMetadata extracts the forwarded headers from the incoming metadata.
func ParseGatewayMetadata(md metadata.MD) *Metadata {
	result := &Metadata{
		Cookies:        make(map[string]string),
		GatewayCookies: make(map[string]string),
	}

	// Handle the main headers
	if vals := md.Get(":authority"); len(vals) > 0 {
		result.Authority = vals[0]
	}

	if vals := md.Get("authorization"); len(vals) > 0 {
		result.Authorization = vals[0]
	}

	if vals := md.Get("content-type"); len(vals) > 0 {
		result.ContentType = vals[0]
	}

	// Handle the grpc-gateway headers
	if vals := md.Get("grpcgateway-authorization"); len(vals) > 0 {
		result.GatewayAuth = vals[0]
	}

	if vals := md.Get("grpcgateway-accept"); len(vals) > 0 {
		result.Accept = vals[0]
	}

	if vals := md.Get("grpcgateway-user-agent"); len(vals) > 0 {
		result.UserAgent = vals[0]
	}

	// Parse the cookies
	if cookieHeader := md.Get("grpcgateway-cookie"); len(cookieHeader) > 0 {
		parseCookies(cookieHeader[0], result.GatewayCookies)
	}

	if cookieHeader := md.Get("cookie"); len(cookieHeader) > 0 {
		parseCookies(cookieHeader[0], result.Cookies)
	}

	// X-Forwarded headers
	if vals := md.Get("x-forwarded-for"); len(vals) > 0 {
		// The first address is the client's: grpc-gateway appends the peer of each hop.
		first, _, _ := strings.Cut(vals[0], ",")
		result.ForwardedFor = strings.TrimSpace(first)
	}

	if vals := md.Get("x-forwarded-host"); len(vals) > 0 {
		result.ForwardedHost = vals[0]
	}

	return result
}

func parseCookies(cookieStr string, target map[string]string) {
	cookies := strings.SplitSeq(cookieStr, "; ")
	for cookie := range cookies {
		parts := strings.SplitN(cookie, "=", 2)
		if len(parts) == 2 {
			target[parts[0]] = parts[1]
		}
	}
}
