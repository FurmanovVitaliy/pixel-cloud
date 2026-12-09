package ssh

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

// forwardArgs are ssh's arguments for a forward of socket on this PC to port on the VPS's
// loopback. The socket is in the private directory: the forward is the owner's alone.
func (s *SSH) forwardArgs(socket string, port int) ([]string, error) {
	dir, err := PrivateDir()
	if err != nil {
		return nil, err
	}

	if filepath.Dir(socket) != dir {
		return nil, fmt.Errorf("the forward's socket %s is not in %s", socket, dir)
	}

	if port <= 0 || port > 65535 {
		return nil, errors.New("the forward's port on the VPS is not a port")
	}

	args := []string{
		"-o", "BatchMode=yes", "-o", "ConnectTimeout=10",
		"-o", "ControlMaster=no", "-o", "ControlPath=none",
		"-o", "ExitOnForwardFailure=yes", "-o", "StreamLocalBindUnlink=yes",
		"-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3",
	}
	args = append(args, s.extra...)

	return append(args, "-N", "-L", socket+":127.0.0.1:"+strconv.Itoa(port), "--", s.dest), nil
}

// Forward forwards socket on this PC to port on the VPS's loopback until ctx ends or ssh
// exits; the channel it returns is closed when ssh has exited. It returns once the socket is
// there.
func (s *SSH) Forward(ctx context.Context, socket string, port int) (<-chan struct{}, error) {
	args, err := s.forwardArgs(socket, port)
	if err != nil {
		return nil, err
	}

	_ = os.Remove(socket)
	cmd := exec.CommandContext(ctx, "ssh", args...) //nolint:gosec // internal command and args, not user-controlled
	errOut := &limitedWriter{limit: 4096}

	cmd.Stderr = errOut
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	exited, done := make(chan error, 1), make(chan struct{})
	go func() {
		exited <- cmd.Wait()

		close(done)
	}()

	deadline := time.After(15 * time.Second)

	for {
		if _, err := os.Stat(socket); err == nil {
			return done, nil
		}

		select {
		case err := <-exited:
			return nil, fmt.Errorf("the forward to the VPS ended: %w: %s", err, errOut.buf.String())
		case <-ctx.Done():
			_ = cmd.Process.Kill()

			<-done

			return nil, ctx.Err()
		case <-deadline: //coverage:ignore // 15s ssh forward startup timeout
			_ = cmd.Process.Kill()

			<-done

			return nil, errors.New("the forward to the VPS did not come up in 15 s")
		case <-time.After(50 * time.Millisecond):
		}
	}
}
