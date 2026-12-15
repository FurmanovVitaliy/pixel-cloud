package httpapi

import (
	"net/http"
	"strings"

	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// steamCallbackPage is where the browser goes after Steam answered a link; the
// account page reads the outcome from its query.
const steamCallbackPage = "/account"

// steamLinkOutcome is what the account page is told: linked, or why not.
func steamLinkOutcome(err error) string {
	if err == nil {
		return "linked"
	}

	switch status.Code(err) {
	case codes.AlreadyExists:
		return "taken"
	case codes.PermissionDenied:
		return "refused"
	case codes.FailedPrecondition:
		return "expired"
	case codes.Unauthenticated:
		return "login"
	default:
		// The other codes are reported as "error" below.
	}

	return "error"
}

// maxSteamAnswerFields bounds the query taken from the browser; Steam's answer has about a
// dozen fields.
const maxSteamAnswerFields = 32

// HandleSteamCallback is the address Steam sends the browser back to after the player signed
// in there: auth checks the answer with Steam and links the account to the player of the
// cookies. The browser then goes to the account page with the outcome.
func (h *handler) HandleSteamCallback(w http.ResponseWriter, r *http.Request) {
	var accessToken, sessionID string
	if c, err := r.Cookie("access_token"); err == nil {
		accessToken = c.Value
	}

	if c, err := r.Cookie("session_id"); err == nil {
		sessionID = c.Value
	}

	query := r.URL.Query()

	answer := map[string]string{}
	for key, values := range query {
		if strings.HasPrefix(key, "openid.") && len(values) == 1 && len(answer) < maxSteamAnswerFields {
			answer[key] = values[0]
		}
	}

	var err error
	if accessToken == "" || sessionID == "" {
		err = status.Error(codes.Unauthenticated, "not logged in")
	} else {
		_, err = h.auth.SteamCallback(r.Context(), &sso.SteamCallbackRequest{
			AccessToken: accessToken,
			SessionId:   sessionID,
			State:       query.Get("state"),
			Answer:      answer,
		})
	}

	http.Redirect(w, r, steamCallbackPage+"?steam="+steamLinkOutcome(err), http.StatusSeeOther)
}
