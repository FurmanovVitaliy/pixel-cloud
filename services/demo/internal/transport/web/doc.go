// Package web is the showcase's HTTP and WebSocket API for visitors, under /demo/api: the
// catalog, the slot, the relay-free ICE servers and the signaling of the session.
//
// Boundaries: called by browsers through the site's proxy; calls domain/showcase and
// transport/station's signaling. There are no cookies and no accounts: the session's token,
// given by POST /demo/api/play, is the visitor's only proof.
// Invariants: a request from another origin than the site's is refused; a visitor's address
// is the proxy's X-Forwarded-For only behind the proxy and only from loopback; a visitor's
// signaling names their session only.
// Errors: JSON {message, service_code} with an HTTP status; the signaling ends with a close
// code of the site's play protocol.
// Concurrency: the handler is safe for concurrent use.
package web
