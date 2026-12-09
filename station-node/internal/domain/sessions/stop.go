package sessions

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"golang.org/x/sys/unix"
)

// StopSession stops the container of a session and releases its resources.
func (s *Service) StopSession(ctx context.Context, sessionID string) error {
	const op = "session.Service.StopSession"

	log := s.log.With("op", op)

	session, start, err := s.claim(sessionID)
	if err != nil {
		return err
	}
	// A start under way ends first: what it took is the session's to give back.
	if start != nil {
		start.cancel()
		<-start.done
	}

	s.streamer.Stop(sessionID)

	s.mu.Lock()
	containerID := session.ContainerID
	s.mu.Unlock()

	// Resources are released only once the container is gone: a container that keeps
	// running still holds the input device and still sends RTP to the session ports.
	if containerID != "" {
		if err := s.ensureContainerGone(ctx, containerID); err != nil {
			s.unclaim(sessionID)
			log.ErrorContext(ctx, "session container is still running, its resources stay reserved",
				slog.String(fieldSessionID, sessionID), slog.Any("error", err))

			return apperror.Wrap(err, ErrContainerStillRuns.WithFields(apperror.ErrorFields{fieldSessionID: sessionID}))
		}
	}

	return s.release(ctx, session)
}

// ensureContainerGone stops the container and, if that fails, kills and removes it.
func (s *Service) ensureContainerGone(ctx context.Context, containerID string) error {
	stopErr := s.runner.Stop(ctx, containerID, s.cfg.StopTimeout)
	if stopErr == nil {
		return nil
	}
	// The caller may have given up waiting; the forced removal must still be attempted.
	return s.runner.Remove(context.WithoutCancel(ctx), containerID)
}

// release gives back the resources of a claimed session whose container is gone and
// only then frees its slot and its user.
func (s *Service) release(ctx context.Context, session *Session) error {
	// The stream reads the sockets that are about to be closed.
	s.streamer.Stop(session.ID)

	err := s.resources.Give(context.WithoutCancel(ctx), session.Username)

	s.mu.Lock()
	s.devices[session.ID].close()
	delete(s.sessions, session.ID)
	delete(s.devices, session.ID)
	delete(s.generations, session.ID)
	delete(s.waiting, session.ID)
	delete(s.senders, session.ID)
	s.disarmWaitLocked(session.ID)
	s.mu.Unlock()

	// The session's Steam goes with it.
	s.removeSteamSession(context.WithoutCancel(ctx), session.ID)

	// A session that started has a directory.
	if session.UserDir != "" {
		s.leaveUserDir(ctx, session)
	}
	// Only data the player's keys opened goes back: nothing else could be opened.
	if s.saves != nil {
		if session.Data {
			s.saves.Upload(session.Username, true)
		} else {
			s.saves.Let(session.Username)
		}
	}

	if s.onEnded != nil {
		s.onEnded(session.ID)
	}

	return err
}

// leaveUserDir readies the directory of an ended session for its copy in the hub: the container
// is gone, so the data is whole. A clean profile goes, it is the session's alone.
func (s *Service) leaveUserDir(ctx context.Context, session *Session) {
	log := s.log

	if s.saves != nil || session.Clean {
		s.openToStation(context.WithoutCancel(ctx), session.UserDir)
	}
	// The session's logs go with the player's directory once the hub has the copy: the last
	// session's are kept apart, or a crash leaves nothing to read.
	if s.cfg.LogsDir != "" {
		if logsErr := keepLogs(filepath.Join(session.UserDir, "logs"), s.cfg.LogsDir); logsErr != nil {
			log.WarnContext(ctx, "failed to keep the session's logs",
				slog.String(fieldSessionID, session.ID), slog.Any("error", logsErr))
		}
	}

	if !session.Clean {
		return
	}

	if removeErr := os.RemoveAll(session.UserDir); removeErr != nil { //coverage:ignore the station's own directory, opened to it above
		log.WarnContext(ctx, "failed to delete the session's clean profile",
			slog.String(fieldSessionID, session.ID), slog.Any("error", removeErr))
	}
}

// How much of a session's logs the station keeps when the session ends.
const (
	keptLogFiles = 32
	keptLogBytes = 8 << 20
)

// keepLogs replaces what dst holds with the logs of a session that ended: its regular files,
// the end of each when it is long. The game could write to src, so nothing in it is
// followed or waited for: a link would give away the station's files, a pipe would hang
// the end of the session.
func keepLogs(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", src)
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	if err := os.RemoveAll(dst); err != nil {
		return err
	}

	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}

	var errs []error

	kept := 0
	for _, entry := range entries {
		if kept == keptLogFiles {
			break
		}

		if !entry.Type().IsRegular() {
			continue
		}

		kept++

		if err := keepLog(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

func keepLog(src, dst string) error {
	fd, err := unix.Open(src, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", src, err)
	}

	in := os.NewFile(uintptr(fd), src)
	defer func() { _ = in.Close() }()

	info, err := in.Stat()
	if err != nil { //coverage:ignore fstat of a descriptor just opened
		return err
	}

	if !info.Mode().IsRegular() { //coverage:ignore the game swaps the file for another kind after the listing
		return fmt.Errorf("%s is not a regular file", src)
	}

	if info.Size() > keptLogBytes {
		if _, seekErr := in.Seek(-keptLogBytes, io.SeekEnd); seekErr != nil { //coverage:ignore a regular file longer than the offset seeks
			return seekErr
		}
	}

	//nolint:gosec // G304: the path is built by the station from its config and its own directories
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil { //coverage:ignore dst was made empty just before, names in a directory are unique
		return err
	}

	if _, err := io.Copy(out, io.LimitReader(in, keptLogBytes)); err != nil { //coverage:ignore the disk failing under the station
		_ = out.Close()
		return err
	}

	return out.Close()
}
