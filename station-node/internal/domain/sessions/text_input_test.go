package sessions

import (
	"bufio"
	"bytes"
	"context"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A text message goes to the container's helper connected to the station's socket; a gamepad
// state goes to the gamepad; text that is not short printable ASCII is typed nowhere.
func TestRouteInput(t *testing.T) {
	t.Parallel()

	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	dir, err := os.MkdirTemp("", "pc-text-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	text, err := listenText(dir, nil)
	require.NoError(t, err)

	defer text.close()

	var gamepad [][]byte

	route := routeInput(slog.New(slog.DiscardHandler), "s1", text, nil, func(_ context.Context, data []byte) { gamepad = append(gamepad, data) })

	route(context.Background(), []byte(`{"type":"text","text":"before the helper"}`)) // nobody to take it yet

	helper, err := (&net.Dialer{}).DialContext(context.Background(), "unix", filepath.Join(dir, TextSocketName))
	require.NoError(t, err)

	defer helper.Close()

	require.Eventually(t, func() bool { text.mu.Lock(); defer text.mu.Unlock(); return text.conn != nil }, time.Second, time.Millisecond)

	route(context.Background(), []byte(`{"btn0":1,"axes0":{"x":0,"y":0}}`))

	for _, bad := range []string{
		`{"type":"text","text":""}`, `{"type":"text","text":"Тарниш"}`,
		`{"type":"text","text":"` + strings.Repeat("a", 65) + `"}`, `{"type":"text","text":"a\nb"}`,
	} {
		route(context.Background(), []byte(bad))
	}

	route(context.Background(), []byte(`{"type":"text","text":"Tarnished 1!"}`))

	assert.Len(t, gamepad, 1, "only the gamepad state reaches the gamepad")
	require.NoError(t, helper.SetReadDeadline(time.Now().Add(time.Second)))
	line, err := bufio.NewReader(helper).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "Tarnished 1!\n", line, "the first and only line the helper gets")
}

// Without a socket directory (network mode host) text goes nowhere and the gamepad still works.
func TestRouteInput_WithoutTextChannel(t *testing.T) {
	t.Parallel()

	var gamepad int

	route := routeInput(slog.New(slog.DiscardHandler), "s1", nil, nil, func(context.Context, []byte) { gamepad++ })
	route(context.Background(), []byte(`{"type":"text","text":"x"}`))
	route(context.Background(), []byte(`{"btn0":1}`))
	assert.Equal(t, 1, gamepad)
}

// What the browser saw of the stream goes to the log, never to the gamepad.
func TestRouteInput_StatsNotGamepad(t *testing.T) {
	t.Parallel()

	var gamepad int

	route := routeInput(slog.New(slog.DiscardHandler), "s1", nil, nil, func(context.Context, []byte) { gamepad++ })
	route(context.Background(), []byte(`{"type":"stats","stats":{"rtt":5,"jitter":120,"lost":3}}`))
	route(context.Background(), []byte(`{"type":"stats"}`))
	assert.Zero(t, gamepad)
}

// The time from a frame's arrival to the screen reaches the log with the rest of the second: the
// station sees it nowhere else.
func TestRouteInput_StatsLogTheDisplay(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	ctx := context.Background()
	route := routeInput(slog.New(slog.NewJSONHandler(&out, nil)), "s1", nil, nil, func(context.Context, []byte) {})
	route(ctx, []byte(`{"type":"stats","stats":{"rtt":5,"shown_ms":14,"shown_max_ms":32}}`))
	assert.Contains(t, out.String(), `"shown_ms":14`)
	assert.Contains(t, out.String(), `"shown_max_ms":32`)
}

// The FlexFEC repair packets the browser got and did not use reach the log as well.
func TestRouteInput_StatsLogTheFEC(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	ctx := context.Background()
	route := routeInput(slog.New(slog.NewJSONHandler(&out, nil)), "s1", nil, nil, func(context.Context, []byte) {})
	route(ctx, []byte(`{"type":"stats","stats":{"fec":20,"fec_unused":18}}`))
	assert.Contains(t, out.String(), `"fec":20`)
	assert.Contains(t, out.String(), `"fec_unused":18`)
}

// The player's choice and the buffer the page pinned reach the log, so that a switch is seen.
func TestRouteInput_StatsLogTheChoice(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	ctx := context.Background()
	route := routeInput(slog.New(slog.NewJSONHandler(&out, nil)), "s1", nil, nil, func(context.Context, []byte) {})
	route(ctx, []byte(`{"type":"stats","stats":{"mode":"smooth","buffer_ms":70}}`))
	assert.Contains(t, out.String(), `"mode":"smooth"`)
	assert.Contains(t, out.String(), `"buffer_ms":70`)
}

// The browser is not trusted: a choice other than fast or smooth is not written as it came.
func TestRouteInput_StatsLogOnlyKnownChoices(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	ctx := context.Background()
	route := routeInput(slog.New(slog.NewJSONHandler(&out, nil)), "s1", nil, nil, func(context.Context, []byte) {})
	route(ctx, []byte(`{"type":"stats","stats":{"mode":"`+strings.Repeat("x", 10000)+`"}}`))
	assert.Contains(t, out.String(), `"mode":"other"`)
	assert.Less(t, out.Len(), 2000)
}

// The frame rate chosen, the intervals between frames and the browser's freezes reach the log;
// more than three numbers of an interval are not written.
func TestRouteInput_StatsLogTheFrames(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	ctx := context.Background()
	route := routeInput(slog.New(slog.NewJSONHandler(&out, nil)), "s1", nil, nil, func(context.Context, []byte) {})
	route(ctx, []byte(`{"type":"stats","stats":{"frame_rate":"30","recv_gap":[16.6,20,48.1,1,2],"show_gap":[16.7,16.7,33.4],"skipped":2,"freezes":1,"freeze_ms":250,"queue_ms":34,"estimate_kbps":8900}}`))
	assert.Contains(t, out.String(), `"frame_rate":"30"`)
	assert.Contains(t, out.String(), `"recv_gap_ms":[16.6,20,48.1]`)
	assert.Contains(t, out.String(), `"show_gap_ms":[16.7,16.7,33.4]`)
	assert.Contains(t, out.String(), `"freeze_ms":250`)
	assert.Contains(t, out.String(), `"queue_ms":34,"estimate_kbps":8900`)
}

// A message with a type that does not unmarshal is told in the log, not lost without a word.
func TestRouteInput_UnreadMessageIsLogged(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	ctx := context.Background()
	route := routeInput(slog.New(slog.NewJSONHandler(&out, nil)), "s1", nil, nil, func(context.Context, []byte) {})
	route(ctx, []byte(`{"type":"stats","stats":{"estimate_kbps":21456.78}}`))
	assert.Contains(t, out.String(), "the player's message was not read")
	assert.NotContains(t, out.String(), "the player's stream")
}

// Each late frame the browser saw is a line with its RTP timestamp, never a gamepad state; no
// more than maxLateFrames of one message.
func TestRouteInput_LateFrames(t *testing.T) {
	t.Parallel()

	var (
		out     bytes.Buffer
		gamepad int
	)

	ctx := context.Background()
	route := routeInput(slog.New(slog.NewJSONHandler(&out, nil)), "s1", nil, nil, func(context.Context, []byte) { gamepad++ })
	route(ctx, []byte(`{"type":"late","late":[{"rtp":123456,"t":1795888041503,"recv_gap":60.1,"show_gap":66.7,"shown_ms":30,"skipped":3}]}`))
	assert.Zero(t, gamepad)
	assert.Contains(t, out.String(), `"rtp":123456`)
	assert.Contains(t, out.String(), `"recv_gap_ms":60.1`)

	out.Reset()

	many := `{"type":"late","late":[` + strings.Repeat(`{"rtp":1},`, 100) + `{"rtp":1}]}`
	route(ctx, []byte(many))
	assert.Equal(t, maxLateFrames, strings.Count(out.String(), "the player's frame late"))
}

// The bitrate a browser asks for reaches the encoder within the station's limits, and nothing
// is sent while it does not change; a key frame is asked for once in a while, not on every
// report of a lost picture.
func TestRouteInput_Bitrate(t *testing.T) {
	t.Parallel()

	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	dir, err := os.MkdirTemp("", "pc-video-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	video, err := listenVideoControl(dir, 3000, 15000, 60, nil)
	require.NoError(t, err)

	defer video.close()

	var gamepad int

	route := routeInput(slog.New(slog.DiscardHandler), "s1", nil, video, func(context.Context, []byte) { gamepad++ })

	encoder, err := (&net.Dialer{}).DialContext(context.Background(), "unix", filepath.Join(dir, VideoControlSocketName))
	require.NoError(t, err)

	defer encoder.Close()

	require.Eventually(t, func() bool {
		video.helper.mu.Lock()
		defer video.helper.mu.Unlock()

		return video.helper.conn != nil
	}, time.Second, time.Millisecond)

	lines := bufio.NewReader(encoder)
	next := func() string {
		require.NoError(t, encoder.SetReadDeadline(time.Now().Add(time.Second)))

		line, readStringErr := lines.ReadString('\n')
		require.NoError(t, readStringErr)

		return line
	}
	// ask sends the browser's message after the pause the station keeps between changes.
	ask := func(message string) {
		video.mu.Lock()
		video.lastBitrate = time.Time{}
		video.mu.Unlock()
		route(context.Background(), []byte(message))
	}
	// away makes the browser's last request older than a reconnect remembers it.
	away := func() {
		video.mu.Lock()
		video.askedAt = time.Now().Add(-reconnectMemory)
		video.mu.Unlock()
	}

	ask(`{"type":"bitrate","kbps":15000}`) // what the encoder started at: nothing to change
	ask(`{"type":"bitrate","kbps":12000}`)
	assert.Equal(t, "bitrate 12000\n", next())
	ask(`{"type":"bitrate","kbps":12000}`)
	ask(`{"type":"bitrate","kbps":100}`)
	assert.Equal(t, "fps 30\n", next(), "under the least the frame rate goes down")
	assert.Equal(t, "bitrate 1000\n", next(), "and the bitrate down to the floor, not the least")
	ask(`{"type":"bitrate","kbps":3500}`)
	assert.Equal(t, "bitrate 3500\n", next(), "at the edge of the least auto keeps the low rate")
	ask(`{"type":"bitrate","kbps":5000}`)
	assert.Equal(t, "fps 60\n", next(), "a little over the least auto takes the full rate back at once")
	assert.Equal(t, "bitrate 5000\n", next())
	ask(`{"type":"bitrate","kbps":3500}`)
	assert.Equal(t, "bitrate 3500\n", next(), "and keeps it down to the least")
	ask(`{"type":"bitrate","kbps":900000}`)
	assert.Equal(t, "bitrate 15000\n", next(), "never over the station's most")
	ask(`{"type":"bitrate","kbps":1000}`)
	assert.Equal(t, "fps 30\n", next())
	assert.Equal(t, "bitrate 1000\n", next())
	// Fast keeps the full rate down to the least: the request says so.
	ask(`{"type":"bitrate","kbps":3000,"fps":"full"}`)
	assert.Equal(t, "fps 60\n", next(), "fast takes the full rate back at the least")
	assert.Equal(t, "bitrate 3000\n", next())
	ask(`{"type":"bitrate","kbps":1000,"fps":"full"}`)
	assert.Equal(t, "fps 30\n", next(), "under the least even fast goes down")
	assert.Equal(t, "bitrate 1000\n", next())
	// A TV that does not keep up with the full rate asks for the low one at any bitrate.
	ask(`{"type":"bitrate","kbps":15000,"fps":"low"}`)
	assert.Equal(t, "bitrate 15000\n", next(), "low keeps the frame rate down over the least")
	ask(`{"type":"bitrate","kbps":3000,"fps":"low"}`)
	assert.Equal(t, "bitrate 3000\n", next())
	ask(`{"type":"bitrate","kbps":1000}`)
	assert.Equal(t, "bitrate 1000\n", next())
	away()
	video.restart() // a new connection long after: the start bitrate, auto's full rate at it
	assert.Equal(t, "fps 60\n", next())
	assert.Equal(t, "bitrate 6000\n", next())
	ask(`{"type":"bitrate","kbps":15000}`)
	assert.Equal(t, "bitrate 15000\n", next())
	video.mu.Lock()
	video.lastKeyframe = time.Time{} // the key frame of the restart is long gone
	video.mu.Unlock()
	route(context.Background(), []byte(`{"type":"bitrate","kbps":5000}`)) // too soon after the last change

	video.keyframe()
	video.keyframe() // a burst of reports is one key frame
	assert.Equal(t, "keyframe\n", next())

	// A new connection: the start bitrate, not the station's most; the change itself
	// starts with a key frame.
	ask(`{"type":"bitrate","kbps":5000}`)
	assert.Equal(t, "bitrate 5000\n", next())
	away()
	video.restart()
	assert.Equal(t, "bitrate 6000\n", next(), "a new connection long after starts at the start bitrate")
	video.keyframe() // the key frame of that change is enough
	// At the start bitrate already: only a key frame.
	video.restart()
	assert.Equal(t, "keyframe\n", next())

	// The codec the browser took goes to the encoder once.
	video.useCodec("h265")
	video.useCodec("h265")
	assert.Equal(t, "codec h265\n", next())
	assert.Zero(t, gamepad, "a bitrate is no gamepad state")
	require.NoError(t, encoder.SetReadDeadline(time.Now().Add(50*time.Millisecond)))

	_, err = lines.ReadString('\n')
	assert.Error(t, err, "nothing else was sent")
}

// A new connection of the player starts at the full frame rate of auto, and soon after the last
// one no higher than the browser asked for then, at the rate it chose: a page that connected
// again after its 4G path fell got 6 Mbit/s at 60 fps of a path that had held under 3, and asked
// for nothing until its data channel opened 27 s later.
func TestVideoControl_Restart(t *testing.T) {
	t.Parallel()

	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	dir, err := os.MkdirTemp("", "pc-video-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	video, err := listenVideoControl(dir, 3000, 15000, 60, nil)
	require.NoError(t, err)

	defer video.close()

	route := routeInput(slog.New(slog.DiscardHandler), "s1", nil, video, func(context.Context, []byte) {})

	encoder, err := (&net.Dialer{}).DialContext(context.Background(), "unix", filepath.Join(dir, VideoControlSocketName))
	require.NoError(t, err)

	defer encoder.Close()

	require.Eventually(t, func() bool {
		video.helper.mu.Lock()
		defer video.helper.mu.Unlock()

		return video.helper.conn != nil
	}, time.Second, time.Millisecond)

	lines := bufio.NewReader(encoder)
	next := func() string {
		require.NoError(t, encoder.SetReadDeadline(time.Now().Add(time.Second)))

		line, readStringErr := lines.ReadString('\n')
		require.NoError(t, readStringErr)

		return line
	}
	ask := func(message string) {
		video.mu.Lock()
		video.lastBitrate = time.Time{}
		video.mu.Unlock()
		route(context.Background(), []byte(message))
	}
	restart := func() {
		video.mu.Lock()
		video.lastBitrate, video.lastKeyframe = time.Time{}, time.Time{}
		video.mu.Unlock()
		video.restart()
	}

	restart()
	assert.Equal(t, "bitrate 6000\n", next(), "the first connection: auto's full rate at the start bitrate")

	ask(`{"type":"bitrate","kbps":2000}`)
	assert.Equal(t, "fps 30\n", next())
	assert.Equal(t, "bitrate 2000\n", next())
	restart()
	assert.Equal(t, "keyframe\n", next(), "connected again soon: where the last connection was")

	ask(`{"type":"bitrate","kbps":9000}`)
	assert.Equal(t, "fps 60\n", next())
	assert.Equal(t, "bitrate 9000\n", next())
	restart()
	assert.Equal(t, "bitrate 6000\n", next(), "never over the start bitrate")

	ask(`{"type":"bitrate","kbps":4000,"fps":"full"}`)
	assert.Equal(t, "bitrate 4000\n", next())
	restart()
	assert.Equal(t, "keyframe\n", next(), "the full rate the player chose stays")

	video.mu.Lock()
	video.askedAt = time.Now().Add(-reconnectMemory)
	video.mu.Unlock()
	restart()
	assert.Equal(t, "bitrate 6000\n", next(), "long after: auto again, its full rate")
}

// The browser takes its codec before the encoder of a new container connects, and an encoder
// that connects again starts anew with H.264 at the most: each connection of the encoder gets
// the codec and the bitrate of the stream.
func TestVideoControl_EncoderConnectsLater(t *testing.T) {
	t.Parallel()

	//nolint:usetesting // unix socket paths must stay short; t.TempDir() names them after the test
	dir, err := os.MkdirTemp("", "pc-video-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	video, err := listenVideoControl(dir, 3000, 15000, 60, nil)
	require.NoError(t, err)

	defer video.close()

	video.useCodec("h265")
	video.setBitrate(8000, "")

	connect := func() (net.Conn, func() string) {
		encoder, err := (&net.Dialer{}).DialContext(context.Background(), "unix", filepath.Join(dir, VideoControlSocketName))
		require.NoError(t, err)

		lines := bufio.NewReader(encoder)

		return encoder, func() string {
			require.NoError(t, encoder.SetReadDeadline(time.Now().Add(time.Second)))

			line, err := lines.ReadString('\n')
			require.NoError(t, err)

			return line
		}
	}

	first, next := connect()
	defer first.Close()

	assert.Equal(t, "codec h265\n", next())
	assert.Equal(t, "bitrate 8000\n", next())

	second, next := connect()
	defer second.Close()

	assert.Equal(t, "codec h265\n", next())
	assert.Equal(t, "bitrate 8000\n", next())
}

// Without a socket directory the encoder keeps its bitrate and nothing breaks.
func TestRouteInput_WithoutVideoControl(t *testing.T) {
	t.Parallel()

	var video *videoControl

	route := routeInput(slog.New(slog.DiscardHandler), "s1", nil, video, func(context.Context, []byte) {})
	route(context.Background(), []byte(`{"type":"bitrate","kbps":8000}`))
	video.keyframe()
	video.close()
}
