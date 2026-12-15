package rtp

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A session container without network sends its RTP to the group's unix sockets; the group
// reads them instead of its UDP ports until they are closed.
func TestListenOnUnixSockets(t *testing.T) {
	t.Parallel()

	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	dir, err := os.MkdirTemp("", "pc-lg-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	lg := NewGroup(GroupData{VideoBufferSize: 1500, AudioBufferSize: 1500, SocketBuffer: 1 << 16})

	require.NoError(t, lg.ListenOnUnixSockets(dir))
	info, err := os.Stat(filepath.Join(dir, VideoSocketName))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o660), info.Mode().Perm())

	for name, read := range map[string]func(context.Context) ([]byte, error){
		VideoSocketName: lg.ReadVideoData, AudioSocketName: lg.ReadAudioData,
	} {
		conn, dialErr := (&net.Dialer{}).DialContext(context.Background(), "unixgram", filepath.Join(dir, name))
		require.NoError(t, dialErr)
		_, dialErr = conn.Write([]byte(name))
		require.NoError(t, dialErr)
		conn.Close()

		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		data, dialErr := read(ctx)

		cancel()
		require.NoError(t, dialErr)
		assert.Equal(t, []byte(name), data)
	}

	require.NoError(t, lg.CloseUnixSockets())
	assert.NoDirExists(t, dir)

	_, err = lg.ReadVideoData(context.Background())
	assert.Error(t, err, "without sockets and UDP ports there is nothing to read")
}

func TestListenOnUnixSockets_RefusesATooLongPath(t *testing.T) {
	t.Parallel()

	lg := NewGroup(GroupData{})
	long := filepath.Join(t.TempDir(), strings.Repeat("d", 100))
	require.NoError(t, os.Mkdir(long, 0o700))

	assert.Error(t, lg.ListenOnUnixSockets(long))
}
