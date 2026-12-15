// Package middleware holds the gateway's edge middlewares: body limit, same-origin check,
// client address, rate limit and the login cookies.
//
// Boundaries: httpapi puts them in front of every route; they know HTTP only, not the services.
// Invariants: a body is bounded before anything reads it; a cross-site write is refused before
// it reaches a service; the client address is the connection's peer, or behind the proxy the last
// address the proxy wrote; tokens leave the gateway only as HttpOnly cookies.
// Errors: they answer the client themselves (403, 413, 415, 429) and do not call next.
// Concurrency: safe for concurrent requests; the rate limiter keeps its counters under a lock.
package middleware
