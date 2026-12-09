// Package httpapi is the gateway's HTTP edge: the only part of PixelCloud open to the internet.
//
// Boundaries: browsers, the TV app and station installers call it; it proxies the REST routes of
// auth and the hub through grpc-gateway, and serves its own: the GitHub and Steam login callbacks,
// the signaling WebSocket (GET /play), /healthz and /readyz. It decides no access itself: it
// passes the login cookies on, and auth and the hub decide.
// Invariants: every request passes the edge middlewares in order (body limit, same origin,
// client address, rate limit, cookies); a client never names gRPC metadata; errors reach the
// client as apperror's JSON, an unknown route 404 and a wrong method 405; the access log keeps no
// client address and no query.
// Errors: New fails on a route it cannot register; Server.Run on an address it cannot listen on,
// or requests that outlive the shutdown timeout.
// Concurrency: handlers run per request; the signaling handler runs three goroutines per
// WebSocket (client to hub, hub to client, ping) and waits for them before it returns.
package httpapi
