package sessions

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path"
	"slices"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
)

// The player's Steam sign-in is apart from their data: the browser gives it only to a
// station the owner trusts, and keeps what that station's Steam renews. Any other station plays
// without it: Steam asks for the QR, and signs out of the player's account at the session's end.

// steamSignInFiles are the files Steam keeps the sign-in in, by their path in the player's Steam
// directory, ~/steam; frontend — SignInFiles carries them. saves — excluded leaves them out of
// the player's data.
var steamSignInFiles = []string{"local.vdf", "config/loginusers.vdf", "config/config.vdf"}

// steamOwnDir is the player's Steam directory in theirs; steam-launch.sh links Steam's files to it.
const steamOwnDir = "steam"

// maxSignInFile bounds a file of the sign-in: config.vdf, the largest, is some 20 KiB.
const maxSignInFile = 48 << 10

// maxSignInMessage keeps a sign-in the station sends within what the browser's channel takes.
const maxSignInMessage = 60 << 10

// signInEvery is how often the station looks whether Steam renewed the sign-in; a renewed one goes
// to the browser once two looks in a row read it the same, so a file Steam is writing never does.
const signInEvery = 5 * time.Second

var errBadSignIn = errors.New("the player's Steam sign-in is not valid")

// SteamSignIn is what the browser's keys message says of the Steam sign-in: whether the owner
// trusts the station with it, and its files, by name in steamSignInFiles, when the browser has one.
type SteamSignIn struct {
	Trusted bool
	Files   map[string][]byte
}

// parseSignIn checks the sign-in of the browser's message: only its known files, each of a size a
// sign-in has.
func parseSignIn(trusted bool, given map[string]string) (SteamSignIn, error) {
	in := SteamSignIn{Trusted: trusted}
	if !trusted || len(given) == 0 {
		return in, nil
	}

	in.Files = map[string][]byte{}

	for name, text := range given {
		data, err := base64.StdEncoding.DecodeString(text)
		if err != nil || !slices.Contains(steamSignInFiles, name) || len(data) == 0 || len(data) > maxSignInFile {
			return SteamSignIn{}, errBadSignIn
		}

		in.Files[name] = data
	}

	return in, nil
}

// signInDigest is the digest of a sign-in's files, all of them: Steam renews local.vdf first and
// writes loginusers.vdf and config.vdf seconds later, so a digest of local.vdf alone kept a
// sign-in whose list of accounts was still empty, and Steam asked for the QR again next time.
func signInDigest(files map[string][]byte) string {
	h := sha256.New()

	for _, name := range steamSignInFiles {
		data, ok := files[name]
		if !ok {
			continue
		}

		_, _ = fmt.Fprintf(h, "%s\x00%d\x00", name, len(data))
		_, _ = h.Write(data)
	}

	return string(h.Sum(nil))
}

// steamSession reports whether the session runs the player's Steam.
func steamSession(spec ContainerSpec) bool {
	return spec.Env["GAME_LAUNCHER"] == "steam"
}

// placeSignIn readies the sign-in in the player's directory before the game starts: a trusted
// station writes the browser's, or keeps the one it has when the browser has none (a copy of the
// player's data from an older station still holds it); any other station takes the sign-in out.
// It gives the digest of the sign-in as the browser knows it: "" when the browser gave none, so
// what the station keeps goes to the browser.
func placeSignIn(userDir string, in SteamSignIn) (string, error) {
	root, err := os.OpenRoot(userDir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()

	if !in.Trusted {
		for _, name := range steamSignInFiles {
			if removeErr := root.Remove(path.Join(steamOwnDir, name)); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
				return "", removeErr
			}
		}

		return "", nil
	}

	if len(in.Files) == 0 {
		return "", nil
	}

	for _, dir := range []string{steamOwnDir, path.Join(steamOwnDir, "config")} {
		if err := root.Mkdir(dir, 0o770); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}

	for name, data := range in.Files {
		if err := writeIn(root, path.Join(steamOwnDir, name), data); err != nil {
			return "", err
		}
	}

	return signInDigest(in.Files), nil
}

// readySignIn readies the sign-in of a steam session in the player's directory and gives the
// container's spec: Steam signs out at the end on a station the owner does not trust.
func readySignIn(spec ContainerSpec, userDir string, in SteamSignIn) (ContainerSpec, string, error) {
	if !steamSession(spec) {
		return spec, "", nil
	}

	known, err := placeSignIn(userDir, in)
	if err != nil {
		return spec, "", apperror.Wrap(err, ErrUserDirFailed.WithFields(apperror.ErrorFields{fieldPath: userDir}))
	}

	if !in.Trusted {
		spec.Env = maps.Clone(spec.Env)
		spec.Env["STEAM_SIGN_OUT"] = "1"
	}

	return spec, known, nil
}

// followSignIn keeps what Steam renews of the sign-in of a running steam session on a trusted
// station.
func (s *Service) followSignIn(sessionID, userDir, known string, spec ContainerSpec, in SteamSignIn) {
	if !in.Trusted || !steamSession(spec) {
		return
	}

	s.wg.Add(1)

	go s.keepSignIn(sessionID, userDir, known)
}

// writeIn writes a file of the root; nothing reads it before the game starts.
func writeIn(root *os.Root, name string, data []byte) error {
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o660)
	if err != nil {
		return err
	}

	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}

	return err
}

// readSignIn reads the sign-in Steam keeps in the player's directory and its digest; nil without
// local.vdf or with an empty one.
func readSignIn(userDir string) (map[string]string, string, error) {
	root, err := os.OpenRoot(userDir)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = root.Close() }()

	files, raw := map[string]string{}, map[string][]byte{}

	for _, name := range steamSignInFiles {
		data, readErr := readIn(root, path.Join(steamOwnDir, name))
		if errors.Is(readErr, fs.ErrNotExist) {
			continue
		}

		if readErr != nil {
			return nil, "", readErr
		}

		raw[name] = data
		files[name] = base64.StdEncoding.EncodeToString(data)
	}

	if len(raw["local.vdf"]) == 0 {
		return nil, "", nil
	}

	return files, signInDigest(raw), nil
}

// readIn reads a regular file of the root, no larger than a sign-in's.
func readIn(root *os.Root, name string) ([]byte, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	if info, statErr := f.Stat(); statErr != nil || !info.Mode().IsRegular() {
		return nil, errBadSignIn
	}

	data, err := io.ReadAll(io.LimitReader(f, maxSignInFile+1))
	if err == nil && len(data) > maxSignInFile {
		err = errBadSignIn
	}

	return data, err
}

// keepSignIn sends the browser the sign-in whenever Steam renews it, while the session runs; known
// is the digest of the sign-in the browser has, seen the one the last look read.
func (s *Service) keepSignIn(sessionID, userDir, known string) {
	defer s.wg.Done()

	log := s.log.With("op", "session.Service.keepSignIn", fieldSessionID, sessionID)
	ticker := time.NewTicker(s.signInEvery)
	seen := known

	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}

		s.mu.Lock()
		session := s.sessions[sessionID]
		running := session != nil && session.Status == StatusReady && session.UserDir == userDir
		s.mu.Unlock()

		if !running {
			return
		}

		files, sum, err := readSignIn(userDir)
		if err != nil {
			log.WarnContext(s.ctx, "failed to read the player's Steam sign-in", slog.Any("error", err))
			continue
		}

		settled := sum == seen
		seen = sum

		if files == nil || sum == known || !settled {
			continue
		}

		if s.sendSignIn(context.WithoutCancel(s.ctx), sessionID, files) {
			known = sum
		}
	}
}

// sendSignIn gives the browser of the session's current stream the sign-in; false when it did not
// go and may on a later try. One too large to send never does: the next session asks for the QR.
func (s *Service) sendSignIn(ctx context.Context, sessionID string, files map[string]string) bool {
	msg, err := json.Marshal(map[string]map[string]string{"steam_sign_in": files})
	if err != nil || len(msg) > maxSignInMessage {
		s.log.WarnContext(ctx, "the player's Steam sign-in is too large to send", slog.String(fieldSessionID, sessionID))
		return true
	}

	s.sendMu.Lock()
	defer s.sendMu.Unlock()

	s.mu.Lock()
	send := s.senders[sessionID]
	s.mu.Unlock()

	if send == nil {
		return false
	}

	if err := send(msg); err != nil {
		s.log.WarnContext(ctx, "failed to give the player's browser the Steam sign-in",
			slog.String(fieldSessionID, sessionID), slog.Any("error", err))

		return false
	}

	return true
}
