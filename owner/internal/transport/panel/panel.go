// Package panel is pixel-cloud-owner's web panel: pages on loopback for the owner alone.
// It does what the owner's commands do, through package owner.
package panel

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"html/template"
	"io/fs"
	"maps"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/authadmin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/hubadmin"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ownerdir"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/adapters/ssh"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/overview"
)

//go:embed templates static
var files embed.FS

const sessionCookie = "pixel-cloud-owner"

// loginTokenTTL bounds an unused login path: a link left in a terminal or a browser's history
// is soon worth nothing. The path pixel-cloud-owner prints at start is opened at once.
const loginTokenTTL = time.Minute

// sessionID is a play session's id, a UUID.
var sessionID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Server is the panel of one owner's directory, served at one loopback address.
type Server struct {
	dir     *ownerdir.Dir
	journal *journal
	// hub reaches the hub's admin API; hubConn keeps its connection.
	hub     func(ctx context.Context) (hubClient, error)
	hubConn *connCache[*hubadmin.Client]
	// auth reaches auth's admin API; authConn keeps its connection.
	auth     func(ctx context.Context) (authClient, error)
	authConn *connCache[*authadmin.Client]
	// shell reaches the VPS the settings name.
	shell func() (ssh.Shell, error)
	pages map[string]*template.Template
	parts *template.Template
	mux   *http.ServeMux
	// host is the address the panel listens on; a request naming another is refused (DNS
	// rebinding), and a change must come from origin (CSRF).
	host   string
	origin string

	mu sync.Mutex
	// tokens log the owner in, each once, until it expires.
	tokens  map[string]time.Time
	session string
	// job is the latest long job, running or done.
	job *runningJob
	// lastOverview is the VPS's previous reading, for its rates.
	lastOverview *overview.Overview
}

// New makes the panel for the directory, served at host (127.0.0.1:port). The owner opens
// loginPath on host to log in.
func New(dir *ownerdir.Dir, host string) (s *Server, loginPath string, err error) {
	session, err := randomID()
	if err != nil {
		return nil, "", err
	}

	s = &Server{
		dir:     dir,
		journal: &journal{path: dir.Path()},
		host:    host,
		origin:  "http://" + host,
		tokens:  map[string]time.Time{},
		session: session,
	}
	s.hubConn = &connCache[*hubadmin.Client]{dial: func(ctx context.Context) (*hubadmin.Client, error) { return hubadmin.Dial(ctx, dir) }}
	s.hub = func(ctx context.Context) (hubClient, error) { return s.hubConn.get(ctx) }
	s.authConn = &connCache[*authadmin.Client]{dial: func(ctx context.Context) (*authadmin.Client, error) { return authadmin.Dial(ctx, dir) }}
	s.auth = func(ctx context.Context) (authClient, error) { return s.authConn.get(ctx) }

	s.shell = func() (ssh.Shell, error) {
		sh, shErr := dir.VPS()
		if shErr != nil {
			return nil, shErr
		}

		return sh, nil
	}
	if s.pages, s.parts, err = loadTemplates(); err != nil {
		return nil, "", err
	}

	s.routes()

	if loginPath, err = s.LoginPath(); err != nil {
		return nil, "", err
	}

	return s, loginPath, nil
}

// Close closes cached admin connections and their SSH forwards.
func (s *Server) Close() {
	s.hubConn.close()
	s.authConn.close()
}

// LoginPath is a fresh one-time path that logs the owner in; the ones given before still work
// until used.
func (s *Server) LoginPath() (string, error) {
	token, err := randomID()
	if err != nil {
		return "", err
	}

	now := time.Now()

	s.mu.Lock()
	for t, expires := range s.tokens {
		if now.After(expires) {
			delete(s.tokens, t)
		}
	}

	s.tokens[token] = now.Add(loginTokenTTL)
	s.mu.Unlock()

	return "/login?token=" + token, nil
}

// templateFuncs are for the screen only: counts, how hot a load is, and how long ago a moment was.
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"station": func() string { return ownerdir.StationBinary },
		"add":     func(a, b int) int { return a + b },
		"heat": func(v float32) string {
			switch {
			case v >= 90:
				return "hot"
			case v >= 70:
				return "warm"
			default:
				return ""
			}
		},
		"age": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}

			d := time.Since(t)

			ahead := d < 0
			if ahead {
				d = -d
			}

			mins := int(d.Round(time.Minute) / time.Minute)

			var text string

			switch {
			case mins < 1:
				text = "just now"
			case mins < 60:
				text = strconv.Itoa(mins) + " min"
			case mins < 48*60:
				h, m := mins/60, mins%60
				if m == 0 {
					text = strconv.Itoa(h) + " h"
				} else {
					text = strconv.Itoa(h) + " h " + strconv.Itoa(m) + " min"
				}
			default:
				text = strconv.Itoa(mins/(60*24)) + " d"
			}

			if ahead && text != "just now" {
				return "in " + text
			}

			return text
		},
	}
}

// sizeFuncs are for the VPS's figures: sizes, rates, shares and spans of time.
func sizeFuncs() template.FuncMap {
	return template.FuncMap{
		"bytes": bytesText,
		// bytesUsed is what of total is not available.
		"bytesUsed": func(total, avail uint64) uint64 {
			if avail > total {
				return 0
			}

			return total - avail
		},
		"rate": func(v float64) string { return bytesText(uint64(v)) + "/s" },
		// share is part of whole in percent, 0 without a whole.
		"share": func(part, whole uint64) float64 {
			if whole == 0 {
				return 0
			}

			return 100 * float64(part) / float64(whole)
		},
		"span": func(d time.Duration) string {
			days, hours := int(d.Hours())/24, int(d.Hours())%24
			switch {
			case days > 0:
				return strconv.Itoa(days) + " d " + strconv.Itoa(hours) + " h"
			case hours > 0:
				return strconv.Itoa(hours) + " h " + strconv.Itoa(int(d.Minutes())%60) + " min"
			default:
				return strconv.Itoa(int(d.Minutes())) + " min"
			}
		},
		"since": time.Since,
	}
}

func loadTemplates() (map[string]*template.Template, *template.Template, error) {
	funcs := templateFuncs()
	maps.Copy(funcs, sizeFuncs())

	parts, err := template.New("parts.html").Funcs(funcs).ParseFS(files, "templates/parts.html")
	if err != nil {
		return nil, nil, err
	}

	pages := map[string]*template.Template{}

	for _, name := range []string{"stations", "journal", "setup", "settings", "vps", "backup", "publish", "sessions", "users", "logins", "invites", "saves", "logs", "reports", "report", "services", "config"} {
		t, err := template.New("layout.html").Funcs(funcs).ParseFS(files, "templates/layout.html", "templates/parts.html", "templates/"+name+".html")
		if err != nil {
			return nil, nil, err
		}

		pages[name] = t
	}

	return pages, parts, nil
}

// route is one page or action of the panel. Every route but GET /login needs the session
// (ServeHTTP); TestAccessMatrix walks this table.
type route struct {
	pattern string
	handler http.HandlerFunc
}

func (s *Server) routeTable() []route {
	return []route{
		{"GET /login", s.login},
		{"GET /{$}", s.stationsPage},
		{"POST /stations/revoke", s.revoke},
		{"POST /stations/accept", s.accept},
		{"POST /stations/ban", s.ban},
		{"POST /stations/trust", s.trust},
		{"POST /stations/forget", s.forget},
		{"GET /journal", s.journalPage},
		{"GET /out/{name}", s.download},
		{"POST /stations/peer-add", s.peerAddAgain},
		{"POST /stations/peer-remove", s.peerRemoveAgain},
		{"GET /users", s.usersPage},
		{"POST /users/block", s.blockUser},
		{"POST /users/delete", s.deleteUser},
		{"GET /users/saves", s.savesPage},
		{"POST /users/saves/restore", s.restoreSaves},
		{"GET /logins", s.loginsPage},
		{"POST /logins/revoke", s.revokeLogin},
		{"POST /logins/revoke-user", s.revokeUserLogins},
		{"GET /invites", s.invitesPage},
		{"POST /invites/create", s.createInvite},
		{"POST /invites/revoke", s.revokeInvite},
		{"GET /sessions", s.sessionsPage},
		{"POST /sessions/stop", s.stopSession},
		{"GET /reports", s.reportsPage},
		{"GET /reports/{station}/{id}", s.reportPage},
		{"GET /vps", s.vpsPage},
		{"GET /services", s.servicesPage},
		{"POST /services/restart", s.restartService},
		{"GET /services/{service}/config", s.configPage},
		{"POST /services/config", s.saveConfig},
		{"GET /logs", s.logsPage},
		{"GET /logs/lines", s.logLines},
		{"POST /vps/unlock", s.unlock},
		{"GET /backup", s.backupPage},
		{"POST /backup/init", s.backupInit},
		{"POST /backup/key", s.backupKey},
		{"POST /backup/timer", s.backupTimer},
		{"POST /backup/run", s.backupRun},
		{"GET /jobs/current", s.jobPart},
		{"GET /publish", s.publishPage},
		{"POST /publish/services", s.publish("services")},
		{"POST /publish/session", s.publish("session")},
		{"POST /publish/station", s.publish("station")},
		{"POST /publish/tv", s.publish("tv")},
		{"GET /settings", s.settingsPage},
		{"POST /settings", s.saveSettings},
		{"POST /settings/restic-password", s.saveResticPassword},
	}
}

func (s *Server) routes() {
	static, _ := fs.Sub(files, "static")
	s.mux = http.NewServeMux()
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	for _, r := range s.routeTable() {
		s.mux.HandleFunc(r.pattern, r.handler)
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; form-action 'self'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")

	if r.Host != s.host {
		http.Error(w, "this panel answers only at "+s.origin, http.StatusForbidden)
		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != s.origin {
		http.Error(w, "a change must come from the panel's own page", http.StatusForbidden)
		return
	}

	if r.URL.Path != "/login" && !s.loggedIn(r) {
		http.Error(w, "not logged in: run pixel-cloud-owner open, or open the link it printed", http.StatusUnauthorized)
		return
	}

	s.mux.ServeHTTP(w, r)
}

func (s *Server) loggedIn(r *http.Request) bool {
	c, err := r.Cookie(sessionCookie)
	return err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.session)) == 1
}

// login takes the one-time token pixel-cloud-owner printed and gives a session cookie for it.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()

	// The token is a map key: its random 256 bits leave a lookup nothing to time.
	token := r.URL.Query().Get("token")

	expires, ok := s.tokens[token]
	if ok {
		delete(s.tokens, token)

		ok = time.Now().Before(expires)
	}
	s.mu.Unlock()

	if !ok {
		http.Error(w, "this link is used or wrong: run pixel-cloud-owner open, or start it again", http.StatusUnauthorized)
		return
	}

	http.SetCookie(w, &http.Cookie{ //nolint:gosec // session cookie policy is same-site and http-only
		Name: sessionCookie, Value: s.session, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func randomID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}

	return hex.EncodeToString(b), nil
}

// bytesText is a size in binary units, as "101 MiB".
func bytesText(n uint64) string {
	const unit = 1024
	if n < unit {
		return strconv.FormatUint(n, 10) + " B"
	}

	v, i := float64(n), -1
	for v >= unit && i < 4 {
		v /= unit
		i++
	}

	prec := 0
	if v < 10 {
		prec = 1
	}

	return strconv.FormatFloat(v, 'f', prec, 64) + " " + [...]string{"KiB", "MiB", "GiB", "TiB", "PiB"}[i]
}
