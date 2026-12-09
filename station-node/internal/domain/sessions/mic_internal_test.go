package sessions

import (
	"encoding/binary"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The player's microphone reaches the container's helper as RTP packets, each with its length
// first; with no helper connected a packet is dropped.
func TestMicFrames(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	mic, err := listenHelper(dir, MicSocketName, nil)
	require.NoError(t, err)
	t.Cleanup(mic.close)

	require.ErrorIs(t, mic.sendFrame([]byte{1}), errNoHelper)

	conn, err := (&net.Dialer{}).DialContext(t.Context(), "unix", filepath.Join(dir, MicSocketName))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	require.Eventually(t, func() bool { return mic.sendFrame([]byte("rtp packet")) == nil }, time.Second, 5*time.Millisecond)

	head := make([]byte, 2)
	_, err = io.ReadFull(conn, head)
	require.NoError(t, err)

	body := make([]byte, binary.BigEndian.Uint16(head))
	_, err = io.ReadFull(conn, body)
	require.NoError(t, err)
	assert.Equal(t, "rtp packet", string(body))
}
