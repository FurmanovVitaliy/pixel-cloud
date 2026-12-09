//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestSmoke is a player's whole path through a system scripts/smoke/smoke.sh brought up:
// invite, register, log in, library, play session, frames, input, end.
//
//nolint:paralleltest // one player's path, step by step, against the one stack
func TestSmoke(t *testing.T) {
	env := smokeEnv(t)

	s, siteErr := newSite(env.site, filepath.Join(env.dir, "ca", "rootCA.pem"))
	if siteErr != nil {
		t.Fatal(siteErr)
	}

	must(t, t.Run("register by invite", func(t *testing.T) {
		registerPlayer(t, env, s)
	}))

	var gameID string

	must(t, t.Run("the station's game in the library", func(t *testing.T) {
		var names []string

		ok := eventually(2*time.Minute, func() bool {
			var catalog struct {
				Games []struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"games"`
			}

			if err := s.get("/games", &catalog); err != nil {
				t.Log(err)
				return false
			}

			names = names[:0]
			for _, g := range catalog.Games {
				names = append(names, g.Name)
				if strings.Contains(strings.ToLower(g.Name), strings.ToLower(env.game)) {
					gameID = g.ID
					return true
				}
			}

			return false
		})
		if !ok {
			t.Fatalf("no game named like %q in the library; it has %q", env.game, names)
		}
	}))

	var sessionID string

	must(t, t.Run("play session", func(t *testing.T) {
		var res struct {
			SessionID string `json:"sessionId"`
		}

		playerEnv := map[string]any{
			"platform": "PLATFORM_WEB", "displayWidth": 1920, "displayHeight": 1080,
			"inputType": "INPUT_GAMEPAD", "inputVendor": "045e", "inputProduct": "02fd",
		}
		// A station is picked only after its first load report (every 30 s): until then the hub
		// answers API-017, no station free.
		var err error

		eventually(90*time.Second, func() bool {
			err = s.post("/play", map[string]any{"gameId": gameID, "playerEnv": playerEnv}, &res)
			return err == nil || !strings.Contains(err.Error(), "API-017")
		})

		if err != nil {
			t.Fatal(err)
		}

		if res.SessionID == "" {
			t.Fatal("POST /play gave no sessionId")
		}

		sessionID = res.SessionID
	}))

	var p *player

	must(t, t.Run("WebRTC connection", func(t *testing.T) {
		var err error
		if p, err = connect(s, sessionID); err != nil {
			t.Fatal(err)
		}

		select {
		case <-p.connected:
		case err := <-p.failed:
			t.Fatal(err)
		case <-time.After(30 * time.Second):
			t.Fatal("not connected in 30 s")
		}
	}))

	defer p.close()

	must(t, t.Run("the game starts", func(t *testing.T) {
		deadline := time.After(3 * time.Minute)

		for {
			select {
			case state := <-p.states:
				t.Log("start:", state)

				if strings.HasPrefix(state, "failed") {
					t.Fatal("the station could not start the game: " + state)
				}

				if state == "running" {
					return
				}
			case err := <-p.failed:
				t.Fatal(err)
			case <-deadline:
				t.Fatal("the game is not running in 3 min")
			}
		}
	}))

	must(t, t.Run("frames reach the player", func(t *testing.T) {
		var gone bool

		ok := eventually(3*time.Minute, func() bool {
			gone = len(smokeContainers(t)) == 0
			return gone || p.videoPackets.Load() >= 300 && p.keyFrames.Load() >= 1
		})

		t.Logf("video %v: %d packets, %d key frames; audio: %d packets", p.videoCodec.Load(), p.videoPackets.Load(), p.keyFrames.Load(), p.audioPackets.Load())

		if gone {
			t.Fatalf("the session's container is gone; its log:\n%s", lastSessionLog(env.dir))
		}

		if !ok {
			t.Fatal("no video in 3 min: want 300 packets and a key frame")
		}
	}))

	must(t, t.Run("input reaches the game", func(t *testing.T) {
		container, node := sessionPad(t)

		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		// The game's own view of its pad: the event node inside its container.
		var events bytes.Buffer

		reader := exec.CommandContext(ctx, "docker", "exec", container, "timeout", "6", "cat", node)
		reader.Stdout = &events

		if err := reader.Start(); err != nil {
			t.Fatal(err)
		}

		time.Sleep(time.Second)

		if err := p.pressSouth(); err != nil {
			t.Fatal(err)
		}

		_ = reader.Wait() // timeout ends cat with 124

		if !pressedSouth(events.Bytes()) {
			t.Fatalf("no press of the south button on %s in %s (%d bytes of events)", node, container, events.Len())
		}
	}))

	must(t, t.Run("the session ends", func(t *testing.T) {
		if err := s.post("/play/end", map[string]string{"gameId": gameID}, nil); err != nil {
			t.Fatal(err)
		}

		ok := eventually(90*time.Second, func() bool {
			return len(smokeContainers(t)) == 0 && stationSessions(t, env.debugURL) == 0
		})
		if !ok {
			t.Fatalf("90 s after POST /play/end: containers %q, station sessions %d", smokeContainers(t), stationSessions(t, env.debugURL))
		}

		var current struct {
			Active bool `json:"active"`
		}

		if err := s.get("/play/current", &current); err != nil {
			t.Fatal(err)
		}

		if current.Active {
			t.Fatal("GET /play/current still has a session")
		}
	}))
}

type smokeEnvironment struct {
	site, dir, game, authLog, debugURL string
}

func smokeEnv(t *testing.T) smokeEnvironment {
	t.Helper()

	e := smokeEnvironment{
		site: os.Getenv("SMOKE_SITE"), dir: os.Getenv("SMOKE_DIR"), game: os.Getenv("SMOKE_GAME"),
		debugURL: "http://127.0.0.1:" + os.Getenv("SMOKE_STATION_DEBUG_PORT"),
	}
	if e.site == "" || e.dir == "" || e.game == "" || os.Getenv("SMOKE_STATION_DEBUG_PORT") == "" {
		t.Fatal("run by scripts/smoke/smoke.sh test: SMOKE_SITE, SMOKE_DIR, SMOKE_GAME, SMOKE_STATION_DEBUG_PORT")
	}

	e.authLog = filepath.Join(e.dir, "logs", "auth.log")

	return e
}

// must stops the path at the first step that failed.
func must(t *testing.T, passed bool) {
	t.Helper()

	if !passed {
		t.FailNow()
	}
}

func eventually(limit time.Duration, ok func() bool) bool {
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(time.Second) {
		if ok() {
			return true
		}
	}

	return ok()
}

func logSize(t *testing.T, path string) int64 {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}

	return info.Size()
}

// codePattern finds the code of an e-mail auth wrote to its log for want of a mail key.
var codePattern = regexp.MustCompile(`email not sent.*?\b(\d{6})\b`)

// emailCode is the code of the last such e-mail written after the offset from.
func emailCode(t *testing.T, path string, from int64) string {
	t.Helper()

	var code string

	ok := eventually(30*time.Second, func() bool {
		data, err := os.ReadFile(path)
		if err != nil || int64(len(data)) < from {
			return false
		}

		matches := codePattern.FindAllSubmatch(data[from:], -1)
		if len(matches) == 0 {
			return false
		}

		code = string(matches[len(matches)-1][1])

		return true
	})
	if !ok {
		t.Fatalf("no e-mail code in %s", path)
	}

	return code
}

func smokeContainers(t *testing.T) []string {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "docker", "ps", "-q", "--filter", "name=^pcsmoke-station-").Output()
	if err != nil {
		t.Fatalf("docker ps: %v", err)
	}

	return strings.Fields(string(out))
}

// sessionPad is the smoke station's session container and the event node of its virtual pad,
// which the station passes to it under the host's own path.
func sessionPad(t *testing.T) (container, node string) {
	t.Helper()

	ids := smokeContainers(t)
	if len(ids) != 1 {
		t.Fatalf("want one session container pcsmoke-station-*, have %q", ids)
	}

	out, err := exec.CommandContext(t.Context(), "docker", "inspect", "--format", "{{json .HostConfig.Devices}}", ids[0]).Output()
	if err != nil {
		t.Fatalf("docker inspect: %v", err)
	}

	var devices []struct {
		PathInContainer string
	}

	if err := json.Unmarshal(out, &devices); err != nil {
		t.Fatal(err)
	}

	for _, d := range devices {
		if strings.HasPrefix(d.PathInContainer, "/dev/input/event") {
			return ids[0], d.PathInContainer
		}
	}

	t.Fatalf("no /dev/input/event* among the container's devices: %s", out)

	return "", ""
}

// Linux input events (linux/input.h) on 64-bit: a timeval, then type, code and value.
const (
	inputEventSize = 24
	evKey          = 1
	btnSouth       = 0x130
)

// pressedSouth says whether the events hold a press of BTN_SOUTH.
func pressedSouth(events []byte) bool {
	for i := 0; i+inputEventSize <= len(events); i += inputEventSize {
		e := events[i : i+inputEventSize]
		if binary.LittleEndian.Uint16(e[16:]) == evKey && binary.LittleEndian.Uint16(e[18:]) == btnSouth &&
			int32(binary.LittleEndian.Uint32(e[20:])) == 1 {
			return true
		}
	}

	return false
}

// lastSessionLog is the end of what the last session's container wrote, kept by the station.
func lastSessionLog(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "station", "last-session-logs", "session.log"))
	if err != nil {
		return err.Error()
	}

	if len(data) > 2000 {
		data = data[len(data)-2000:]
	}

	return string(data)
}

// newInvite is an invite made on the server, as an operator makes one: USER, or ADMIN with "-admin".
func newInvite(t *testing.T, env smokeEnvironment, flags ...string) string {
	t.Helper()

	args := append([]string{"-config", filepath.Join(env.dir, "conf", "auth.yaml")}, flags...)

	out, err := exec.CommandContext(t.Context(), filepath.Join(env.dir, "bin", "invite"), args...).Output()
	if err != nil {
		t.Fatalf("invite: %v", err)
	}

	invite, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")

	return invite
}

// account is an account the test made: its email and what it logs in with.
type account struct {
	email, username, password string
}

func newAccount(t *testing.T) account {
	t.Helper()

	stamp := time.Now().UnixNano()
	a := account{email: fmt.Sprintf("smoke-%d@example.com", stamp), username: fmt.Sprintf("smoke%d", stamp)}

	password, err := loginValue(a.email, "smoke-"+time.Now().Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}

	a.password = password

	return a
}

// registerPlayer registers a new account by a fresh invite, logs it in and confirms its email
// with the code auth wrote to its log: s is then that player's site.
func registerPlayer(t *testing.T, env smokeEnvironment, s *site, inviteFlags ...string) account {
	t.Helper()

	a := newAccount(t)
	invite := newInvite(t, env, inviteFlags...)
	from := logSize(t, env.authLog)

	if err := s.post("/auth/register", map[string]string{"email": a.email, "username": a.username, "password": a.password, "inviteCode": invite}, nil); err != nil {
		t.Fatal(err)
	}

	if err := s.post("/auth/login", map[string]any{"email": a.email, "password": a.password, "appId": 1}, nil); err != nil {
		t.Fatal(err)
	}

	if err := s.post("/auth/verify-email", map[string]string{"code": emailCode(t, env.authLog, from)}, nil); err != nil {
		t.Fatal(err)
	}

	return a
}

// stationSessions is how many sessions the station's debug API lists; -1 when it does not answer.
func stationSessions(t *testing.T, debugURL string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, debugURL+"/debug/session/list", http.NoBody)
	if err != nil {
		return -1
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return -1
	}
	defer func() { _ = res.Body.Close() }()

	var list struct {
		Sessions []json.RawMessage `json:"sessions"`
	}

	if json.NewDecoder(res.Body).Decode(&list) != nil {
		return -1
	}

	return len(list.Sessions)
}
