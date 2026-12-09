// Package remote runs the owner's commands on the VPS over the system ssh, through the
// WireGuard tunnel. What the VPS answers is data for the owner's PC, never code.
package ssh

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Shell runs one command on the VPS.
type Shell interface {
	Run(ctx context.Context, command string, stdin io.Reader, stdout, stderr io.Writer) error
}

// SSH is the system ssh to one destination. ssh never asks for anything (keys come from the
// agent or ssh's own configuration), and one connection carries the commands that follow.
type SSH struct {
	dest  string
	extra []string
	// unshared: this connection neither joins nor leaves a shared one.
	unshared bool
}

// New is ssh to dest, user@host; extra are more ssh options, e.g. -i key.
func New(dest string, extra ...string) *SSH { return &SSH{dest: dest, extra: extra} }

// Unshared is this ssh on a connection of its own. The shared one is found by host and user
// only, not by key: a connection a restricted key opened would carry the others' commands.
func (s *SSH) Unshared() *SSH {
	u := *s
	u.unshared = true

	return &u
}

// Args are ssh's arguments for command; the destination follows "--".
func (s *SSH) Args(command string) ([]string, error) {
	args := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=10"}
	if s.unshared {
		args = append(args, "-o", "ControlMaster=no", "-o", "ControlPath=none")
	} else {
		dir, err := PrivateDir()
		if err != nil {
			return nil, err
		}

		args = append(args,
			"-o", "ControlMaster=auto",
			"-o", "ControlPath="+filepath.Join(dir, "pco-%C"),
			"-o", "ControlPersist=300")
	}

	args = append(args, s.extra...)

	return append(args, "--", s.dest, command), nil
}

// PrivateDir is where ssh keeps the shared connection's socket: a directory of this user's that
// no one else writes to. Whoever could put a socket there first would get the commands and
// what they are given, the LUKS passphrase among them.
func PrivateDir() (string, error) {
	if runtime := os.Getenv("XDG_RUNTIME_DIR"); runtime != "" && private(runtime) == nil {
		return runtime, nil
	}

	cache, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("no private directory for ssh's connection: %w", err)
	}

	dir := filepath.Join(cache, "pixel-cloud-owner")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}

	if err := private(dir); err != nil {
		return "", err
	}

	return dir, nil
}

// private refuses a directory that is not this user's or that others can write to.
func private(dir string) error {
	info, err := os.Lstat(dir) //nolint:gosec // path derived from the owner registry, not external input
	if err != nil {            //coverage:ignore // Lstat on directory just created by MkdirAll
		return err
	}

	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || int(st.Uid) != os.Getuid() || info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("%s is not a private directory of this user", dir)
	}

	return nil
}

// Run runs a command on the VPS over SSH.
func (s *SSH) Run(ctx context.Context, command string, stdin io.Reader, stdout, stderr io.Writer) error {
	args, err := s.Args(command)
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(ctx, "ssh", args...) //nolint:gosec // internal command and args, not user-controlled
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr

	return cmd.Run()
}

// limitedWriter keeps up to limit bytes and notes when more came.
type limitedWriter struct {
	buf   bytes.Buffer
	limit int64
	over  bool
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if room := w.limit - int64(w.buf.Len()); int64(len(p)) > room {
		w.over = true
		if room > 0 {
			w.buf.Write(p[:room])
		}

		return len(p), nil
	}

	return w.buf.Write(p)
}

// Output runs command and returns what it printed, at most limit bytes: the VPS does not get
// to fill the owner's memory. ssh's or the command's complaint goes into the error.
func Output(ctx context.Context, sh Shell, command string, limit int64) (string, error) {
	return Exchange(ctx, sh, command, nil, limit)
}

// Exchange is Output with stdin for the command. Both of the VPS's streams are bounded.
func Exchange(ctx context.Context, sh Shell, command string, stdin io.Reader, limit int64) (string, error) {
	out := &limitedWriter{limit: limit}

	errOut := &limitedWriter{limit: 4096}
	if err := sh.Run(ctx, command, stdin, out, errOut); err != nil {
		if msg := strings.TrimSpace(errOut.buf.String()); msg != "" {
			return "", fmt.Errorf("%s: %w: %s", command, err, msg)
		}

		return "", fmt.Errorf("%s: %w", command, err)
	}

	if out.over {
		return "", fmt.Errorf("%s: the VPS sent more than %d bytes", command, limit)
	}

	return out.buf.String(), nil
}
