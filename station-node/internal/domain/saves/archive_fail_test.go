package saves

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A file the station cannot read fails the pack: a copy without it would lose the player's data.
func TestPack_AFileItCannotRead(t *testing.T) {
	t.Parallel()

	if os.Geteuid() == 0 {
		t.Skip("root reads any file")
	}

	dir := t.TempDir()
	write(t, filepath.Join(dir, "save.dat"), "x")
	require.NoError(t, os.Chmod(filepath.Join(dir, "save.dat"), 0))
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "save.dat"), 0o600) })

	require.Error(t, Pack(dir, io.Discard))
	require.Error(t, Pack(filepath.Join(dir, "none"), io.Discard), "a directory that is not there")
}

// A fifo, a socket or a device is no data of the player's: it is left out.
func TestPack_LeavesOutWhatIsNoFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	write(t, filepath.Join(dir, "save.dat"), "x")
	require.NoError(t, syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600))

	var buf bytes.Buffer
	require.NoError(t, Pack(dir, &buf))

	dst := filepath.Join(t.TempDir(), "user_1")
	require.NoError(t, Unpack(&buf, dst))
	assert.FileExists(t, filepath.Join(dst, "save.dat"))
	assert.NoFileExists(t, filepath.Join(dst, "pipe"))
}

// A copy that is not a gzipped tar, or whose entries contradict each other, fails and leaves the
// player's directory as it was.
func TestUnpack_ABrokenCopy(t *testing.T) {
	t.Parallel()

	for name, copyOf := range map[string]io.Reader{
		"not gzip": strings.NewReader("not a copy"),
		"a file, then a directory of its name": archiveOf(t,
			&tar.Header{Name: "a", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
			&tar.Header{Name: "a", Typeflag: tar.TypeDir, Mode: 0o755}),
		"a file under a file": archiveOf(t,
			&tar.Header{Name: "a", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
			&tar.Header{Name: "a/b", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4}),
		"a link under a file": archiveOf(t,
			&tar.Header{Name: "a", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
			&tar.Header{Name: "a/b", Typeflag: tar.TypeSymlink, Linkname: "c"}),
		"a link over a full directory": archiveOf(t,
			&tar.Header{Name: "d/x", Typeflag: tar.TypeReg, Mode: 0o644, Size: 4},
			&tar.Header{Name: "d", Typeflag: tar.TypeSymlink, Linkname: "c"}),
	} {
		dst := filepath.Join(t.TempDir(), "user_1")
		write(t, filepath.Join(dst, "keep"), "mine")

		require.Error(t, Unpack(copyOf, dst), name)
		assert.Equal(t, "mine", read(t, filepath.Join(dst, "keep")), name)
	}

	require.Error(t, Unpack(archiveOf(t), filepath.Join(t.TempDir(), "no", "parent", "user_1")),
		"a directory whose parent is not there")
}

// A sign-in file of the station that is a directory or too large is no sign-in to keep.
func TestReadSmall_RefusesWhatIsNoSignIn(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "steam", "local.vdf"), 0o755))
	write(t, filepath.Join(dir, "big"), strings.Repeat("x", maxSignInFile+1))

	root, err := os.OpenRoot(dir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })

	_, err = readSmall(root, "steam/local.vdf")
	require.Error(t, err)
	_, err = readSmall(root, "big")
	require.Error(t, err)

	assert.Nil(t, ownSignIn(dir), "a directory in its place is no sign-in")
	assert.Nil(t, ownSignIn(filepath.Join(dir, "none")))
}
