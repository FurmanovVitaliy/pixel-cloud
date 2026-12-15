package sessions

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
)

// containerInputDir is where the session sees its event nodes. The directory mount hides a
// device node docker created at the same path, so the station's pad is bound on top of it.
const containerInputDir = "/dev/input"

// attachSteamInput gives a steam session its own uinput when this PC can isolate it.
// Otherwise the session starts as before and Steam Input stays off.
func (s *Service) attachSteamInput(ctx context.Context, sessionID, evdev string, spec *ContainerSpec) func() {
	stop, err := s.openSteamInput(sessionID, evdev, spec)
	if err != nil {
		s.log.InfoContext(ctx, "steam input stays off",
			slog.String(fieldSessionID, sessionID), slog.Any("error", err))

		return nil
	}

	return stop
}

func (s *Service) openSteamInput(sessionID, evdev string, spec *ContainerSpec) (func(), error) {
	if s.steamInput == nil {
		return nil, errors.New("the station runs no steam input driver")
	}

	if err := s.steamInput.Ready(); err != nil {
		return nil, err
	}

	dir, err := s.steamInputDir(sessionID)
	if err != nil {
		return nil, err
	}

	node, stop, err := s.steamInput.Start(sessionID)
	if err != nil {
		_ = os.RemoveAll(dir)

		return nil, err
	}

	// The directory first: a later file bind keeps the station's pad visible on top of it.
	// Major 13 is the kernel's input major. Nodes Steam creates after start are not on the
	// --device list, and the directory holds no other event node.
	spec.Devices = append(spec.Devices, node+":/dev/uinput")
	spec.Mounts = append(spec.Mounts,
		Mount{Source: dir, Target: containerInputDir},
		Mount{Source: evdev, Target: containerInputDir + "/" + filepath.Base(evdev)},
	)
	spec.Env["PIXELCLOUD_STEAM_INPUT"] = "1"
	spec.Groups = deviceGroups(spec.Devices)
	spec.DeviceRules = append(spec.DeviceRules, "c 13:* rwm")

	return func() {
		stop()

		if err := os.RemoveAll(dir); err != nil && s.ctx != nil {
			s.log.WarnContext(s.ctx, "steam input directory stayed", slog.Any("error", err))
		}
	}, nil
}

// steamInputDir is the directory udev publishes this session's event nodes into. The game can
// walk it and open the nodes; it cannot create names there.
func (s *Service) steamInputDir(sessionID string) (string, error) {
	if !s.steamInput.ValidID(sessionID) {
		return "", errors.New("bad session id")
	}

	if err := s.steamInput.DirReady(); err != nil {
		return "", err
	}

	dir := s.steamInput.Dir(sessionID)
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}

	if err := os.Mkdir(dir, 0o750); err != nil {
		return "", err
	}

	if !s.separateGameUser() {
		return dir, nil
	}

	if err := os.Chown(dir, os.Getuid(), s.cfg.GameGID); err != nil {
		_ = os.RemoveAll(dir)

		return "", err
	}

	return dir, nil
}
