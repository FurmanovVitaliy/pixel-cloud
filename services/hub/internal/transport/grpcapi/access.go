package grpcapi

import (
	"github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/common/utils/grpc/grpcapp"
	"google.golang.org/grpc"
)

// callerGateway is the gateway as its certificate names it (spiffe://pixelcloud/gateway).
const callerGateway = "gateway"

// class is who a method serves and how the hub tells them.
type class string

const (
	// classAnonymous is anyone; the method checks what it is given (a recovery file).
	classAnonymous class = "anonymous"
	// classPlayer is the caller of the login cookies, which auth checks; their own data only.
	classPlayer class = "player"
	// classInstaller is a station's installer, by its install code or enrollment token.
	classInstaller class = "installer"
	// classStation is a station, by the name it registered with and the tunnel address it
	// registered from.
	classStation class = "station"
	// classOwner is the owner's panel, by a certificate from the owner's CA.
	classOwner class = "owner"
)

// rule is who may call a method: the service that passes the call on (empty: the caller itself),
// and for whom.
type rule struct {
	caller string
	class  class
}

// access is every method of the hub's three listeners. Each listener takes only its own
// services; the gateway's refuses a method missing here (grpcapp.AllowCallers).
var access = map[string]rule{
	"/hub.GameLibrary/GamesLibrary":        {callerGateway, classPlayer},
	"/hub.GameLibrary/Game":                {callerGateway, classPlayer},
	"/hub.GameLibrary/RefreshSteamLibrary": {callerGateway, classPlayer},

	"/hub.StationEnrollment/CreateInstallCode": {callerGateway, classPlayer},
	"/hub.StationEnrollment/Enroll":            {callerGateway, classInstaller},
	"/hub.StationEnrollment/EnrollStatus":      {callerGateway, classInstaller},

	"/hub.GatewayHub/BindPlayer":            {callerGateway, classPlayer},
	"/hub.GatewayHub/CurrentPlay":           {callerGateway, classPlayer},
	"/hub.GatewayHub/EndPlay":               {callerGateway, classPlayer},
	"/hub.GatewayHub/MyStats":               {callerGateway, classPlayer},
	"/hub.GatewayHub/StreamSignalingWebRTC": {callerGateway, classPlayer},
	"/hub.GatewayHub/IceServers":            {callerGateway, classPlayer},
	"/hub.GatewayHub/PlayerKeys":            {callerGateway, classPlayer},
	"/hub.GatewayHub/AddPlayerDevice":       {callerGateway, classPlayer},
	"/hub.GatewayHub/RemovePlayerDevice":    {callerGateway, classPlayer},
	"/hub.GatewayHub/SetNextArchiveKeys":    {callerGateway, classPlayer},
	"/hub.GatewayHub/SetSteamSignIn":        {callerGateway, classPlayer},
	"/hub.GatewayHub/TouchLayouts":          {callerGateway, classPlayer},
	"/hub.GatewayHub/SetTouchLayouts":       {callerGateway, classPlayer},
	"/hub.GatewayHub/RecoveryChallenge":     {callerGateway, classAnonymous},
	"/hub.GatewayHub/RecoverAccount":        {callerGateway, classAnonymous},

	"/hub.StationNodeHub/RegisterStation":       {"", classStation},
	"/hub.StationNodeHub/StreamData":            {"", classStation},
	"/hub.StationNodeHub/StreamSignalingWebRTC": {"", classStation},
	"/hub.StationNodeHub/PutSaves":              {"", classStation},
	"/hub.StationNodeHub/PutSessionReport":      {"", classStation},
	"/hub.StationNodeHub/GetSaves":              {"", classStation},

	"/admin.HubAdmin/ListStations":       {"", classOwner},
	"/admin.HubAdmin/ListPlaySessions":   {"", classOwner},
	"/admin.HubAdmin/StopPlaySession":    {"", classOwner},
	"/admin.HubAdmin/DeleteSaves":        {"", classOwner},
	"/admin.HubAdmin/ListSaves":          {"", classOwner},
	"/admin.HubAdmin/RestoreSaves":       {"", classOwner},
	"/admin.HubAdmin/ListEnrolled":       {"", classOwner},
	"/admin.HubAdmin/AcceptStation":      {"", classOwner},
	"/admin.HubAdmin/BanStation":         {"", classOwner},
	"/admin.HubAdmin/ForgetStation":      {"", classOwner},
	"/admin.HubAdmin/CertifyStation":     {"", classOwner},
	"/admin.HubAdmin/ListSessionReports": {"", classOwner},
	"/admin.HubAdmin/GetSessionReport":   {"", classOwner},
}

// Listeners' services: the stations', the gateway's and the owner's panel's.
var (
	StationServices = []*grpc.ServiceDesc{&pb.StationNodeHub_ServiceDesc}
	GatewayServices = []*grpc.ServiceDesc{&pb.GameLibrary_ServiceDesc, &pb.GatewayHub_ServiceDesc, &pb.StationEnrollment_ServiceDesc}
	AdminServices   = []*grpc.ServiceDesc{&admin.HubAdmin_ServiceDesc}
)

// GatewayCallers is who may call each method of the gateway's listener, from access: the
// gateway's certificate, and no one else.
func GatewayCallers() grpcapp.Callers {
	rules := grpcapp.Callers{}

	for method, r := range access {
		if r.caller != "" {
			rules[method] = []string{r.caller}
		}
	}

	return rules
}
