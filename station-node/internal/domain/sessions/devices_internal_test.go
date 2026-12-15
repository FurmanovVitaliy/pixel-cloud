package sessions

import (
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A device only root's group opens gives the game no group; a device that is not there neither.
func TestDeviceGroups_LeavesOutRootAndWhatIsNotThere(t *testing.T) {
	t.Parallel()

	null, err := os.Stat("/dev/null")
	require.NoError(t, err)
	assert.Empty(t, deviceGroups([]string{"/dev/null", "/dev/pixel-cloud-none"}), "%v is root's", null.Name())
}

// A device of another group gives the game that group, once however many devices share it. A
// file of the test's own stands for one, so the test does not hang on the machine's devices.
func TestDeviceGroups_GivesADevicesGroupOnce(t *testing.T) {
	t.Parallel()

	if os.Getegid() == 0 {
		t.Skip("root's group is left out")
	}

	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	require.NoError(t, os.WriteFile(a, nil, 0o600))
	require.NoError(t, os.WriteFile(b, nil, 0o600))

	assert.Equal(t, []string{strconv.Itoa(os.Getegid())}, deviceGroups([]string{a, b + ":/dev/b"}))
}

// The socket root must be set, be a real directory of the station's user, and be closed to
// others' writes; one that cannot be made is an error.
func TestPrivateDir(t *testing.T) {
	t.Parallel()

	require.ErrorContains(t, privateDir(""), "session.socket_dir")

	base := t.TempDir()
	require.NoError(t, privateDir(filepath.Join(base, "new")))
	require.NoError(t, privateDir(filepath.Join(base, "new")), "the station's own, made before")

	require.Error(t, privateDir(filepath.Join(base, "none", "deeper")), "its parent is not there")

	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	require.ErrorContains(t, privateDir(file), "must be a directory")

	open := filepath.Join(base, "open")
	require.NoError(t, os.Mkdir(open, 0o700))
	require.NoError(t, os.Chmod(open, 0o777))
	require.ErrorContains(t, privateDir(open), "others cannot write in")
}

// A session's socket directory is not made under a root the station cannot write, nor over a
// leftover it cannot remove.
func TestSocketDir_Fails(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}

	s := &Service{log: slog.New(slog.DiscardHandler)}

	s.cfg.SocketDir = ""
	_, err := s.socketDir("s1")
	require.Error(t, err)

	readOnly := filepath.Join(t.TempDir(), "ro")
	require.NoError(t, os.Mkdir(readOnly, 0o500))
	t.Cleanup(func() { _ = os.Chmod(readOnly, 0o700) })

	s.cfg.SocketDir = readOnly
	_, err = s.socketDir("s1")
	require.Error(t, err, "the root is read-only")

	root := filepath.Join(t.TempDir(), "root")
	locked := filepath.Join(root, "s1", "locked")
	require.NoError(t, os.MkdirAll(locked, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(locked, "f"), nil, 0o600))
	require.NoError(t, os.Chmod(locked, 0o500))
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	s.cfg.SocketDir = root
	_, err = s.socketDir("s1")
	require.Error(t, err, "a leftover it cannot remove")
}

// A helper socket is not bound where there is no directory; a packet too long for its frame is
// refused, and a write on a connection gone fails.
func TestHelperChannel_Fails(t *testing.T) {
	t.Parallel()

	_, err := listenHelper(filepath.Join(t.TempDir(), "none"), "x.sock", nil)
	require.Error(t, err)

	dir := t.TempDir()
	helper, err := listenHelper(dir, "x.sock", nil)
	require.NoError(t, err)
	t.Cleanup(helper.close)

	require.ErrorIs(t, helper.sendFrame(make([]byte, 0x10000)), errBadFrame)

	conn, err := (&net.Dialer{}).DialContext(t.Context(), "unix", filepath.Join(dir, "x.sock"))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return helper.send("hi") == nil }, time.Second, 5*time.Millisecond)
	require.NoError(t, conn.Close())

	helper.mu.Lock()
	_ = helper.conn.Close()
	helper.mu.Unlock()

	require.Error(t, helper.send("hi"))
	require.Error(t, helper.sendFrame([]byte{1}))
}
