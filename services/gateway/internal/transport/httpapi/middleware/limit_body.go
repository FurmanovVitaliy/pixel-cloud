package middleware

import "net/http"

// MaxBodyBytes bounds a request's body. grpc-gateway decodes a JSON body whole into memory before
// gRPC refuses a message over 4 MiB: one 64 MiB body took the gateway from 26 to 357 MiB. The
// largest body a client sends is a Steam sign-in, sealed, under 128 KiB with its wraps.
const MaxBodyBytes = 1 << 20

// LimitBody refuses a body over maxBytes: at once with 413 when its Content-Length says so, and,
// for a body without a length, by ending it at maxBytes, which fails its decoding.
func LimitBody(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > maxBytes {
				http.Error(w, "the body is too large", http.StatusRequestEntityTooLarge)
				return
			}

			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			next.ServeHTTP(w, r)
		})
	}
}
