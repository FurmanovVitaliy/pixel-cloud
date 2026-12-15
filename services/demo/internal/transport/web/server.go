package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	pbWebRTC "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub/domain/webrtc"
	"github.com/FurmanovVitaliy/pixel-cloud/services/demo/internal/domain/showcase"
	"github.com/gorilla/websocket"
)

// maxBody bounds a request's body: a play request is a few hundred bytes.
const maxBody = 16 << 10

// Showcase is what the visitors ask of the showcase.
type Showcase interface {
	Catalog() []showcase.Entry
	SessionDuration() time.Duration
	Bind(ctx context.Context, address, gameID string, env showcase.PlayerEnv) (showcase.Bound, error)
	Connect(ctx context.Context, sessionID, token string) error
	Disconnect(ctx context.Context, sessionID string)
	End(ctx context.Context, sessionID, token string) error
}

// Signaling is the way between a visitor's connection and the station.
type Signaling interface {
	// Attach opens the way for a session's connection; false while another holds it.
	Attach(sessionID string) (<-chan *pbWebRTC.WrtcSignalingMessage, bool)
	Detach(sessionID string, ch <-chan *pbWebRTC.WrtcSignalingMessage)
	ToStation(ctx context.Context, msg *pbWebRTC.WrtcSignalingMessage) error
}

// Options are the web API's settings.
type Options struct {
	// Origin is the site's origin, such as https://play.example.com; a request with another
	// Origin is refused. Empty lets every origin in, for a local run.
	Origin string
	// BehindProxy: the visitor's address is the proxy's X-Forwarded-For, taken from loopback only.
	BehindProxy bool
	// StunURLs are the ICE servers a visitor gets: STUN only, the showcase gives no relay.
	StunURLs []string
	// KeepAlive are the signaling WebSocket's timings.
	KeepAlive KeepAlive
	// MessagesPerSecond and MessageBurst bound a visitor's signaling messages.
	MessagesPerSecond int
	MessageBurst      int
}

// KeepAlive are the timings of the signaling WebSocket.
type KeepAlive struct {
	PongWait   time.Duration
	PingPeriod time.Duration
	WriteWait  time.Duration
}

// Handler is the web API.
type Handler struct {
	log       *slog.Logger
	showcase  Showcase
	signaling Signaling
	opts      Options
	upgrader  websocket.Upgrader
}

// New is the web API over the showcase and its station's signaling.
func New(log *slog.Logger, sc Showcase, sig Signaling, opts Options) *Handler {
	h := &Handler{log: log.With(slog.String("op", "web")), showcase: sc, signaling: sig, opts: opts}
	h.upgrader = websocket.Upgrader{CheckOrigin: h.sameOrigin, ReadBufferSize: 4096, WriteBufferSize: 4096}

	return h
}

// Routes is the API's router.
func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /demo/api/catalog", h.catalog)
	mux.HandleFunc("POST /demo/api/play", h.play)
	mux.HandleFunc("POST /demo/api/end", h.end)
	mux.HandleFunc("GET /demo/api/ice-servers", h.iceServers)
	mux.HandleFunc("GET /demo/api/signaling", h.signal)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	return mux
}

func (h *Handler) catalog(w http.ResponseWriter, _ *http.Request) {
	entries := h.showcase.Catalog()

	out := catalogDTO{Games: make([]gameDTO, 0, len(entries)), SessionSeconds: int64(h.showcase.SessionDuration() / time.Second)}
	for i := range entries {
		out.Games = append(out.Games, toGameDTO(entries[i]))
	}

	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) play(w http.ResponseWriter, r *http.Request) {
	if !h.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "DEMO-007", "another site's request")
		return
	}

	var req playDTO
	if !readJSON(w, r, &req) {
		return
	}

	bound, err := h.showcase.Bind(r.Context(), h.clientAddress(r), req.GameID, req.PlayerEnv.toDomain())
	if err != nil {
		h.refuse(w, err)
		return
	}

	writeJSON(w, http.StatusOK, boundDTO{SessionID: bound.SessionID, DemoToken: bound.Token, ExpiresAtMs: bound.ExpiresAt.UnixMilli()})
}

func (h *Handler) end(w http.ResponseWriter, r *http.Request) {
	if !h.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "DEMO-007", "another site's request")
		return
	}

	var req endDTO
	if !readJSON(w, r, &req) {
		return
	}

	if err := h.showcase.End(r.Context(), req.SessionID, req.DemoToken); err != nil {
		h.refuse(w, err)
		return
	}

	writeJSON(w, http.StatusOK, struct{}{})
}

func (h *Handler) iceServers(w http.ResponseWriter, _ *http.Request) {
	out := iceServersDTO{IceServers: []iceServerDTO{}}
	if len(h.opts.StunURLs) > 0 {
		out.IceServers = append(out.IceServers, iceServerDTO{URLs: h.opts.StunURLs})
	}

	writeJSON(w, http.StatusOK, out)
}

// refuse answers a refusal of the showcase.
func (h *Handler) refuse(w http.ResponseWriter, err error) {
	var tooMany *showcase.TooManyPlaysError

	switch {
	case errors.As(err, &tooMany):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(tooMany.RetryAfter.Seconds()))))
		writeError(w, http.StatusTooManyRequests, "DEMO-004", "too many demo sessions from this address, wait a minute")
	case errors.Is(err, showcase.ErrNoStation):
		writeError(w, http.StatusServiceUnavailable, "DEMO-001", "the demo is closed right now")
	case errors.Is(err, showcase.ErrBusy):
		writeError(w, http.StatusConflict, "DEMO-002", "someone is playing the demo right now")
	case errors.Is(err, showcase.ErrUnknownGame):
		writeError(w, http.StatusNotFound, "DEMO-003", "no such game in the demo")
	case errors.Is(err, showcase.ErrNotFound):
		writeError(w, http.StatusNotFound, "DEMO-006", "no such demo session")
	default:
		h.log.Warn("the showcase failed a request", slog.Any("error", err))
		writeError(w, http.StatusServiceUnavailable, "DEMO-005", "the demo's server did not answer, try again")
	}
}

// sameOrigin lets in a request with no Origin or the site's.
func (h *Handler) sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")

	return h.opts.Origin == "" || origin == "" || origin == h.opts.Origin
}

// clientAddress is the visitor's address: an IPv4 address or an IPv6 /64, which a household
// or a carrier's NAT shares.
func (h *Handler) clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}

	addr, err := netip.ParseAddr(host)
	if err == nil && h.opts.BehindProxy && addr.IsLoopback() {
		first, _, _ := strings.Cut(r.Header.Get("X-Forwarded-For"), ",")
		if forwarded, fErr := netip.ParseAddr(strings.TrimSpace(first)); fErr == nil {
			addr = forwarded
		}
	}

	if err != nil {
		return host
	}

	addr = addr.Unmap()
	if addr.Is6() {
		prefix, _ := addr.Prefix(64)
		return prefix.String()
	}

	return addr.String()
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "DEMO-000", "the request is not valid JSON")
		return false
	}

	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, serviceCode, message string) {
	writeJSON(w, code, errorDTO{Message: message, ServiceCode: serviceCode})
}
