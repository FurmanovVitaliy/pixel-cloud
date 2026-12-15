package grpcapi

import (
	sso "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/sso"
	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/grpcapp"
)

// The services that call auth, as their certificates name them (spiffe://pixelcloud/<name>).
const (
	callerGateway = "gateway"
	callerHub     = "hub"
)

// class is who a method serves, past the service that passes the call on.
type class string

const (
	// classAnonymous is anyone; the method checks what it is given (a password, a code, a state).
	classAnonymous class = "anonymous"
	// classPlayer is the caller of the login cookies, acting on their own account only.
	classPlayer class = "player"
	// classAdmin is a player whose account has the ADMIN role now (read from the database).
	classAdmin class = "admin"
	// classService is another service, about a player it names.
	classService class = "service"
)

// rule is who may call a method: the service that passes the call on, and for whom.
type rule struct {
	caller string
	class  class
}

// access is every method of auth's main listener; a method missing here is refused to everyone
// (grpcapp.AllowCallers).
var access = map[string]rule{
	"RegisterUser":         {callerGateway, classAnonymous},
	"Registration":         {callerGateway, classAnonymous},
	"Login":                {callerGateway, classAnonymous},
	"RefreshToken":         {callerGateway, classAnonymous},
	"OAuth":                {callerGateway, classAnonymous},
	"GithubCallback":       {callerGateway, classAnonymous},
	"RequestPasswordReset": {callerGateway, classAnonymous},
	"ResetPasswordByCode":  {callerGateway, classAnonymous},
	"StartTvLogin":         {callerGateway, classAnonymous},
	"GetTvLogin":           {callerGateway, classAnonymous},
	"PollTvLogin":          {callerGateway, classAnonymous},

	"Logout":             {callerGateway, classPlayer},
	"ActiveSessions":     {callerGateway, classPlayer},
	"RevokeSession":      {callerGateway, classPlayer},
	"RevokeAppSessions":  {callerGateway, classPlayer},
	"RevokeAllSessions":  {callerGateway, classPlayer},
	"CurrentUser":        {callerGateway, classPlayer},
	"SteamLink":          {callerGateway, classPlayer},
	"SteamCallback":      {callerGateway, classPlayer},
	"SteamUnlink":        {callerGateway, classPlayer},
	"ChangePassword":     {callerGateway, classPlayer},
	"VerifyEmail":        {callerGateway, classPlayer},
	"ResendVerification": {callerGateway, classPlayer},
	"ClaimTvLogin":       {callerGateway, classPlayer},
	"FinishTvLogin":      {callerGateway, classPlayer},

	"BlockUser":    {callerGateway, classAdmin},
	"CreateInvite": {callerGateway, classAdmin},
	"RevokeInvite": {callerGateway, classAdmin},
	"Invites":      {callerGateway, classAdmin},

	"VerifyAccess":            {callerHub, classService},
	"SessionAlive":            {callerHub, classService},
	"RecoveryAccount":         {callerHub, classService},
	"ResetPasswordByRecovery": {callerHub, classService},
	"CheckPassword":           {callerHub, classService},
	"NotifyAccount":           {callerHub, classService},
}

// Callers is who may call each method of auth's main listener, from access.
func Callers() grpcapp.Callers {
	rules := grpcapp.Callers{}

	for m, r := range access {
		rules[fullMethod(m)] = []string{r.caller}
	}

	return rules
}

func fullMethod(name string) string {
	return "/" + sso.Auth_ServiceDesc.ServiceName + "/" + name
}
