package ssh

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

// The forward to the hub's admin listener ends in a socket of the owner's private directory,
// on a connection of its own: no TCP port opens on the owner's PC.
func TestForwardArgs(t *testing.T) {
	runtime := t.TempDir()
	require.NoError(t, os.Chmod(runtime, 0o700))
	t.Setenv("XDG_RUNTIME_DIR", runtime)

	dir, err := PrivateDir()
	require.NoError(t, err)

	socket := filepath.Join(dir, "hub-admin.sock")

	args, err := New("root@192.0.2.1").forwardArgs(socket, 44048)
	require.NoError(t, err)

	n := len(args)
	assert.Equal(t, []string{"-N", "-L", socket + ":127.0.0.1:44048", "--", "root@192.0.2.1"}, args[n-5:])

	for _, opt := range []string{"BatchMode=yes", "ExitOnForwardFailure=yes", "StreamLocalBindUnlink=yes", "ControlMaster=no", "ControlPath=none"} {
		assert.Contains(t, args, opt)
	}

	_, err = New("root@192.0.2.1").forwardArgs("/tmp/hub-admin.sock", 44048)
	require.Error(t, err, "a socket outside the private directory")
	_, err = New("root@192.0.2.1").forwardArgs(socket, 0)
	assert.Error(t, err)
}

func TestForward_Lifecycle(t *testing.T) {
	runtime := t.TempDir()
	require.NoError(t, os.Chmod(runtime, 0o700))
	t.Setenv("XDG_RUNTIME_DIR", runtime)

	bin := t.TempDir()
	sshBin := filepath.Join(bin, "ssh")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	// 1. ssh creates the socket and stays open until ctx is canceled.
	script := "#!/bin/sh\nsock=\"\"\nfor a in \"$@\"; do case \"$a\" in *:127.0.0.1:*) sock=${a%%:127.0.0.1:*};; esac; done\ntouch \"$sock\"\nexec sleep 10\n"
	require.NoError(t, os.WriteFile(sshBin, []byte(script), 0o755))

	ctx, cancel := context.WithCancel(context.Background())
	done, err := New("root@192.0.2.1").Forward(ctx, filepath.Join(runtime, "hub.sock"), 44048)
	require.NoError(t, err)
	cancel()
	<-done

	// 2. ssh exits immediately with an error.
	require.NoError(t, os.WriteFile(sshBin, []byte("#!/bin/sh\necho bad >&2\nexit 1\n"), 0o755))

	_, err = New("root@192.0.2.1").Forward(context.Background(), filepath.Join(runtime, "hub2.sock"), 44048)
	require.ErrorContains(t, err, "bad")

	// 3. ctx canceled while waiting for socket.
	require.NoError(t, os.WriteFile(sshBin, []byte("#!/bin/sh\nexec sleep 10\n"), 0o755))

	ctx3, cancel3 := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel3()

	_, err = New("root@192.0.2.1").Forward(ctx3, filepath.Join(runtime, "hub3.sock"), 44048)
	require.Error(t, err)

	// 4. invalid forwardArgs or missing ssh binary.
	_, err = New("root@192.0.2.1").Forward(context.Background(), "/tmp/bad.sock", 44048)
	require.Error(t, err)
	t.Setenv("PATH", t.TempDir())

	_, err = New("root@192.0.2.1").Forward(context.Background(), filepath.Join(runtime, "hub4.sock"), 44048)
	require.Error(t, err)
}
