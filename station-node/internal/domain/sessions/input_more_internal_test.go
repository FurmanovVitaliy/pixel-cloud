package sessions

import (
	"bufio"
	"bytes"
	"context"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// shortDir is a directory whose path a unix socket can be bound in.
func shortDir(t *testing.T) string {
	t.Helper()

	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	dir, err := os.MkdirTemp("", "pc-in-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	return dir
}

// A key reaches the container's helper as its line; a key without a helper, or one out of range,
// is logged and goes nowhere.
func TestRouteInput_Pointer(t *testing.T) {
	t.Parallel()

	dir := shortDir(t)
	text, err := listenText(dir, nil)
	require.NoError(t, err)

	defer text.close()

	helper, err := (&net.Dialer{}).DialContext(context.Background(), "unix", filepath.Join(dir, TextSocketName))
	require.NoError(t, err)

	defer helper.Close()

	require.Eventually(t, func() bool { text.mu.Lock(); defer text.mu.Unlock(); return text.conn != nil }, time.Second, time.Millisecond)

	var out bytes.Buffer

	log := slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug}))
	routeInput(log, "s1", text, nil, nil)(context.Background(), []byte(`{"type":"key","code":0,"down":true}`))
	routeInput(log, "s1", nil, nil, nil)(context.Background(), []byte(`{"type":"key","code":30,"down":true}`))
	routeInput(log, "s1", text, nil, nil)(context.Background(), []byte(`{"type":"key","code":30,"down":true}`))

	require.NoError(t, helper.SetReadDeadline(time.Now().Add(time.Second)))
	line, err := bufio.NewReader(helper).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "\x1bk 30 1\n", line, "a key line starts with ESC, which typed text cannot hold")
	assert.Equal(t, 2, bytes.Count(out.Bytes(), []byte("did not reach the game")))
}

// A frame rate the station does not know is written as other.
func TestKnownFrameRate(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "60", knownFrameRate("60"))
	assert.Equal(t, "other", knownFrameRate("144; rm -rf"))
}

// An encoder that connects again gets the frame rate the stream had fallen to; a session without
// a control socket takes no codec.
func TestVideoControl_AReconnectedEncoderGetsTheRate(t *testing.T) {
	t.Parallel()

	var none *videoControl
	none.useCodec("vp9")

	dir := shortDir(t)
	video, err := listenVideoControl(dir, 3000, 15000, 60, nil)
	require.NoError(t, err)

	defer video.close()

	video.mu.Lock()
	video.fps = 30
	video.mu.Unlock()

	encoder, err := (&net.Dialer{}).DialContext(context.Background(), "unix", filepath.Join(dir, VideoControlSocketName))
	require.NoError(t, err)

	defer encoder.Close()

	require.NoError(t, encoder.SetReadDeadline(time.Now().Add(time.Second)))
	line, err := bufio.NewReader(encoder).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "fps 30\n", line)
}
