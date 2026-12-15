package middleware

import (
	"mime"
	"net/http"
	"strings"
)

// SameOrigin refuses the cross-site requests a browser sends with the player's cookies. The login
// cookies are SameSite=None, so a page of any site can make the browser send a form to the gateway
// with them; it cannot read the answer, but the request does its work. A request that changes
// something (any method but GET, HEAD, OPTIONS):
//   - with an Origin header not among allowed is refused with 403: a browser always names the page
//     a cross-site request comes from;
//   - with a body that is not application/json is refused with 415: a form can send only
//     text/plain, urlencoded or multipart without a CORS preflight, and the preflight is refused
//     to other origins.
//
// A request without Origin is not a browser's (the TV app, the station's installer) and passes the
// first check; it still needs a JSON body.
func SameOrigin(allowed []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if safeMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}

			if origin := r.Header.Get("Origin"); origin != "" && !originAllowed(origin, allowed) {
				http.Error(w, "cross-site request refused", http.StatusForbidden)
				return
			}

			if r.ContentLength != 0 && !isJSON(r.Header.Get("Content-Type")) {
				http.Error(w, "the body must be application/json", http.StatusUnsupportedMediaType)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func safeMethod(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

func originAllowed(origin string, allowed []string) bool {
	for _, a := range allowed {
		if strings.EqualFold(origin, a) {
			return true
		}
	}

	return false
}

func isJSON(contentType string) bool {
	media, _, err := mime.ParseMediaType(contentType)

	return err == nil && media == "application/json"
}
