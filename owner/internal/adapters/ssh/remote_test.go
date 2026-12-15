package ssh

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The destination comes after "--": nothing in it is read as an option of ssh.
func TestArgs_DestinationAfterDoubleDash(t *testing.T) {
	t.Parallel()

	args, err := New("root@192.0.2.1", "-i", "/k").Args("wg show")
	require.NoError(t, err)

	n := len(args)
	require.GreaterOrEqual(t, n, 3)
	assert.Equal(t, []string{"--", "root@192.0.2.1", "wg show"}, args[n-3:])
	assert.Contains(t, args, "BatchMode=yes", "ssh never stops to ask")
	assert.Contains(t, args, "ControlMaster=auto", "one connection carries the commands")
	assert.Equal(t, []string{"-i", "/k"}, args[n-5:n-3])
}

func TestOutput_Limit(t *testing.T) {
	t.Parallel()

	fake := &Fake{Answers: map[string]string{"cat big": strings.Repeat("x", 2048)}}
	_, err := Output(context.Background(), fake, "cat big", 1024)
	require.ErrorContains(t, err, "more than")

	out, err := Output(context.Background(), fake, "cat big", 4096)
	require.NoError(t, err)
	assert.Len(t, out, 2048)
}

func TestOutput_StderrInError(t *testing.T) {
	t.Parallel()

	fake := &Fake{Fail: map[string]error{"wg show": errors.New("exit status 1")}, Stderr: map[string]string{"wg show": "wg: not found"}}
	_, err := Output(context.Background(), fake, "wg show", 1024)
	require.ErrorContains(t, err, "wg: not found")
	assert.Equal(t, []string{"wg show"}, fake.Commands)
}

// The control socket lives only where no one else can put one first: the commands, and the
// LUKS passphrase on stdin, would go to whoever listens on it.
func TestControlDir_Private(t *testing.T) {
	runtime := t.TempDir()
	require.NoError(t, os.Chmod(runtime, 0o700))
	t.Setenv("XDG_RUNTIME_DIR", runtime)

	dir, err := PrivateDir()
	require.NoError(t, err)
	assert.Equal(t, runtime, dir)

	// A runtime directory others write to is not used.
	require.NoError(t, os.Chmod(runtime, 0o777))
	home := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", home)

	dir, err = PrivateDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "pixel-cloud-owner"), dir)
	info, err := os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())

	// Without a runtime directory: the private one, never the shared temporary directory.
	t.Setenv("XDG_RUNTIME_DIR", "")

	dir, err = PrivateDir()
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, "pixel-cloud-owner"), dir)

	// A private directory others can write to is refused, not repaired.
	require.NoError(t, os.Chmod(dir, 0o777))

	_, err = PrivateDir()
	assert.Error(t, err)
}

// What the VPS prints on either stream is bounded, also when the command is given stdin.
func TestExchange_BoundsBothStreams(t *testing.T) {
	t.Parallel()

	big := strings.Repeat("x", 1<<20)
	fake := &Fake{Answers: map[string]string{"grep": big}}
	_, err := Exchange(context.Background(), fake, "grep", strings.NewReader("line\n"), 64)
	require.ErrorContains(t, err, "more than")
	assert.Equal(t, []byte("line\n"), fake.Stdin["grep"])

	fake = &Fake{Fail: map[string]error{"grep": errors.New("exit status 2")}, Stderr: map[string]string{"grep": big}}
	_, err = Exchange(context.Background(), fake, "grep", nil, 64)
	require.Error(t, err)
	assert.Less(t, len(err.Error()), 8192, "the complaint is cut")

	fake = &Fake{Fail: map[string]error{"grep": errors.New("exit status 2")}}
	_, err = Exchange(context.Background(), fake, "grep", nil, 64)
	require.ErrorContains(t, err, "exit status 2")
}

func TestSSH_RunAndUnsharedAndPrivateDirErrors(t *testing.T) {
	bin := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\necho ok\n"), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	out, err := Output(context.Background(), New("root@192.0.2.1").Unshared(), "echo ok", 64)
	require.NoError(t, err)
	assert.Equal(t, "ok\n", out)

	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "")

	_, err = New("root@192.0.2.1").Args("id")
	require.Error(t, err)
	require.Error(t, New("root@192.0.2.1").Run(context.Background(), "id", nil, nil, nil))
	_, err = New("root@192.0.2.1").forwardArgs("/tmp/x.sock", 44048)
	require.Error(t, err)

	// PrivateDir MkdirAll failure when XDG_CACHE_HOME is a file.
	notDir := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(notDir, nil, 0o600))
	t.Setenv("XDG_CACHE_HOME", notDir)

	_, err = PrivateDir()
	require.Error(t, err)
}
