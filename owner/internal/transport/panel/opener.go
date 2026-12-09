package panel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"
)

// ListenOpener listens on the unix socket path for pixel-cloud-owner open: only the owner's
// user reaches it. A socket left by a panel that died is replaced.
func ListenOpener(path string) (net.Listener, error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", path)
	if err != nil {
		return nil, err
	}

	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		return nil, err
	}

	return ln, nil
}

// ServeOpener gives each connection a fresh login path, until ln is closed.
func (s *Server) ServeOpener(ln net.Listener) error {
	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}

			return err
		}

		path, err := s.LoginPath()
		if err == nil {
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			_, _ = fmt.Fprintln(conn, path)
		}

		_ = conn.Close()
	}
}

// RequestLoginPath asks the running panel at the socket path for a login path.
func RequestLoginPath(path string) (string, error) {
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(context.Background(), "unix", path)
	if err != nil {
		return "", fmt.Errorf("the panel is not running as a service (%w): pixel-cloud-owner install-service", err)
	}
	defer func() { _ = conn.Close() }()

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))

	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("the panel gave no login link: %w", err)
	}

	path = strings.TrimSpace(line)
	if !strings.HasPrefix(path, "/login?token=") {
		return "", fmt.Errorf("the panel answered %q", path)
	}

	return path, nil
}
