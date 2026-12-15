package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
)

// The player types text (a character's name) without a keyboard: the browser sends it on the
// input channel and a helper in the container types it into the game's X display.
// The station listens on a socket in the session's socket directory and the helper connects
// to it: the station never connects to a path the game could have replaced with a link to
// another socket of the host. Nothing is added to the station's own input devices.

// TextSocketName is the socket the station listens on for the container's text helper.
const TextSocketName = "text.sock"

// MicSocketName is the socket the station listens on for the container's microphone helper, which
// takes the player's microphone as RTP packets, each with its length first.
const MicSocketName = "mic.sock"

// maxTextLength is the longest text one message types.
const maxTextLength = 64

// inputMessage is what the input channel carries besides gamepad states: a text to type, the
// bitrate the player's browser asks for, or what the browser saw of the stream.
type inputMessage struct {
	Type string `json:"type"`
	Text string `json:"text"`
	Kbps int    `json:"kbps"`
	// FPS "full" keeps the session's frame rate down to the least bitrate: the player chose
	// fast. "low" keeps the low rate at any bitrate: a TV that drops frames at the
	// full one. Otherwise it comes back at twice the least.
	FPS   string       `json:"fps"`
	Stats *streamStats `json:"stats"`
	// Late: the frames of the last second that came or showed late.
	Late []playerLateFrame `json:"late"`
	// The keyboard and the mouse: Code is a key's evdev code; Down a key or
	// a button pressed (else released); DX and DY the mouse's move, DY a wheel's steps; Button X's
	// button number.
	Code   int  `json:"code"`
	Down   bool `json:"down"`
	DX     int  `json:"dx"`
	DY     int  `json:"dy"`
	Button int  `json:"button"`
}

// playerLateFrame is a frame the player's browser got or showed later than 1.5 usual intervals
// after the last one: by its RTP timestamp it meets the station's and the encoder's lines.
type playerLateFrame struct {
	RTP uint32 `json:"rtp"`
	// T is when it came, the browser's wall clock in ms.
	T       int64   `json:"t"`
	RecvGap float64 `json:"recv_gap"`
	ShowGap float64 `json:"show_gap"`
	Shown   float64 `json:"shown_ms"`
	Skipped int     `json:"skipped"`
}

// maxLateFrames is the most late frames of one message written: the browser is not trusted.
const maxLateFrames = 30

// streamStats is what the player's browser saw of the stream over the last second, sent each
// second for the station's log: the browser's buffer and delay are seen nowhere else.
// Numbers only; -1 is a value the browser did not have.
type streamStats struct {
	RTT            int `json:"rtt"`
	Jitter         int `json:"jitter"`
	Decode         int `json:"decode"`
	Delay          int `json:"delay"`
	Kbps           int `json:"kbps"`
	Target         int `json:"target"`
	FPS            int `json:"fps"`
	Lost           int `json:"lost"`
	Received       int `json:"received"`
	Dropped        int `json:"dropped"`
	KeyFrames      int `json:"key_frames"`
	KeyFramesAsked int `json:"key_frames_asked"`
	// From a frame's arrival to the screen: the decoder and the wait for the display.
	Shown    int `json:"shown_ms"`
	ShownMax int `json:"shown_max_ms"`
	// FlexFEC repair packets the browser got and did not use over the second.
	FEC       int `json:"fec"`
	FECUnused int `json:"fec_unused"`
	// The player's choice, fast or smooth, and the buffer the page pinned for it.
	Mode   string `json:"mode"`
	Buffer int    `json:"buffer_ms"`
	// The player's frame rate, 30, 60 or auto; FPS is what came.
	FrameRate string `json:"frame_rate"`
	// Intervals between frames coming and showing: median, 95th percentile, most (ms); shows
	// the display missed; the browser's freezes of the second and their length.
	RecvGap  []float64 `json:"recv_gap"`
	ShowGap  []float64 `json:"show_gap"`
	Skipped  int       `json:"skipped"`
	Freezes  int       `json:"freezes"`
	FreezeMs int       `json:"freeze_ms"`
	// The queue the frames show and the path's room as the page's regulator knows it.
	Queue    int `json:"queue_ms"`
	Estimate int `json:"estimate_kbps"`
}

const (
	messageText    = "text"
	messageBitrate = "bitrate"
	fpsFull        = "full"
	fpsLow         = "low"
	messageStats   = "stats"
	messageLate    = "late"
	messageKey     = "key"
	messageMouse   = "mouse"
	messageButton  = "button"
	messageWheel   = "wheel"
)

// The keyboard and the mouse go to the container's helper as lines it alone reads: ESC first, which
// an older helper, typing printable text only, drops rather than types.
const (
	helperCommand = "\x1b"
	// resetLine releases whatever keys and buttons the helper holds: the stream ended.
	resetLine = helperCommand + "r"
	// maxEvdevKey is the last evdev key code X takes (255 - 8).
	maxEvdevKey = 247
	// maxMove bounds one move of the mouse; maxWheel one wheel's steps.
	maxMove  = 4000
	maxWheel = 20
)

// xButtons are the mouse buttons the helper presses: left, middle, right, back, forward.
var xButtons = map[int]bool{1: true, 2: true, 3: true, 8: true, 9: true}

var errBadPointer = errors.New("a key, move, button or wheel out of bounds")

// pointerLine is the helper's line of a keyboard or mouse message; the browser is not trusted.
func pointerLine(msg inputMessage) (string, error) {
	down := 0
	if msg.Down {
		down = 1
	}

	var ok bool

	var line string

	switch msg.Type {
	case messageKey:
		ok, line = msg.Code >= 1 && msg.Code <= maxEvdevKey, fmt.Sprintf("k %d %d", msg.Code, down)
	case messageMouse:
		ok = abs(msg.DX) <= maxMove && abs(msg.DY) <= maxMove && (msg.DX != 0 || msg.DY != 0)
		line = fmt.Sprintf("m %d %d", msg.DX, msg.DY)
	case messageButton:
		ok, line = xButtons[msg.Button], fmt.Sprintf("b %d %d", msg.Button, down)
	default: // messageWheel
		ok, line = msg.DY != 0 && abs(msg.DY) <= maxWheel, fmt.Sprintf("w %d", msg.DY)
	}

	if !ok {
		return "", errBadPointer
	}

	return helperCommand + line, nil
}

func abs(v int) int {
	if v < 0 {
		return -v
	}

	return v
}

// isPointer tells the keyboard's and the mouse's messages.
func isPointer(t string) bool {
	return t == messageKey || t == messageMouse || t == messageButton || t == messageWheel
}

var (
	errBadText       = errors.New("the text is empty, too long or not printable ASCII")
	errNoHelper      = errors.New("the container's helper is not connected")
	errNoTextChannel = errors.New("the session has no socket directory: text input needs network_mode none")
)

// parseMessage tells whether data is a message with a type. Gamepad states, the rest of the
// channel, have no type and are not unmarshalled here. One that names a type and does not
// unmarshal gives the error: it is no message, and it was lost without a word (a fraction in an
// integer field — the page's stats unlogged for 14-53 s after a cut).
func parseMessage(data []byte) (inputMessage, bool, error) {
	if !bytes.Contains(data, []byte(`"type"`)) {
		return inputMessage{}, false, nil
	}

	var msg inputMessage
	if err := json.Unmarshal(data, &msg); err != nil {
		return inputMessage{}, false, err
	}

	known := msg.Type == messageText || msg.Type == messageBitrate || msg.Type == messageStats || msg.Type == messageLate ||
		isPointer(msg.Type)

	return msg, known, nil
}

// checkText tells whether the text may be typed: short printable ASCII.
func checkText(text string) error {
	if text == "" || len(text) > maxTextLength {
		return errBadText
	}

	for i := range len(text) {
		if c := text[i]; c < 0x20 || c > 0x7e {
			return errBadText
		}
	}

	return nil
}

// listenText binds the socket the container's text helper connects to; the lines the helper sends
// back are the game's cursor.
func listenText(dir string, cursor *cursorRelay) (*helperChannel, error) {
	return listenHelperLines(dir, TextSocketName, nil, cursor.line)
}

// routeInput sends the text messages of the input channel to the container's text helper, the
// bitrate the browser asks for to the encoder, what the browser saw of the stream to the log,
// and the rest to the virtual gamepad. The text itself is never logged.
func routeInput(log *slog.Logger, sessionID string, text *helperChannel, video *videoControl, gamepad func(context.Context, []byte)) func(context.Context, []byte) {
	return func(ctx context.Context, data []byte) {
		msg, typed, err := parseMessage(data)
		if err != nil {
			log.WarnContext(ctx, "the player's message was not read", slog.Any("error", err))
		}

		if !typed {
			gamepad(ctx, data)
			return
		}

		if msg.Type == messageBitrate {
			video.setBitrate(msg.Kbps, msg.FPS)
			return
		}

		if msg.Type == messageStats {
			if msg.Stats != nil {
				logStats(ctx, log, sessionID, *msg.Stats)
			}

			return
		}

		if msg.Type == messageLate {
			logLate(ctx, log, sessionID, msg.Late)
			return
		}

		if isPointer(msg.Type) {
			routePointer(ctx, log, text, msg)
			return
		}

		err = checkText(msg.Text)
		if err == nil && text == nil {
			err = errNoTextChannel
		}

		if err == nil {
			err = text.send(msg.Text)
		}

		if err != nil {
			log.WarnContext(ctx, "the player's text was not typed", slog.Any("error", err))
		}
	}
}

// routePointer hands a key, a move, a button or a wheel to the container's helper, which presses it
// in the game's X display with XTest: nothing reaches the station's own input devices.
func routePointer(ctx context.Context, log *slog.Logger, text *helperChannel, msg inputMessage) {
	line, err := pointerLine(msg)
	if err == nil && text == nil {
		err = errNoTextChannel
	}

	if err == nil {
		err = text.send(line)
	}

	if err != nil {
		log.DebugContext(ctx, "the player's key or mouse did not reach the game", slog.Any("error", err))
	}
}

// knownMode is the player's choice as the station knows it: the browser is not trusted, and
// anything else is not written as it came.
func knownMode(mode string) string {
	switch mode {
	case "fast", "smooth", "":
		return mode
	default:
		return "other"
	}
}

// knownFrameRate is the player's frame rate as the station knows it, like knownMode.
func knownFrameRate(rate string) string {
	switch rate {
	case "30", "60", "auto", "":
		return rate
	default:
		return "other"
	}
}

// logStats writes a second of the stream as the player's browser saw it, one line a second.
func logStats(ctx context.Context, log *slog.Logger, sessionID string, s streamStats) {
	log.InfoContext(ctx, "the player's stream",
		slog.String(fieldSessionID, sessionID),
		slog.Int("rtt_ms", s.RTT),
		slog.Int("jitter_ms", s.Jitter),
		slog.Int("decode_ms", s.Decode),
		slog.Int("delay_ms", s.Delay),
		slog.Int("kbps", s.Kbps),
		slog.Int("target_kbps", s.Target),
		slog.Int("fps", s.FPS),
		slog.Int("lost", s.Lost),
		slog.Int("received", s.Received),
		slog.Int("dropped", s.Dropped),
		slog.Int("key_frames", s.KeyFrames),
		slog.Int("key_frames_asked", s.KeyFramesAsked),
		slog.Int("shown_ms", s.Shown),
		slog.Int("shown_max_ms", s.ShownMax),
		slog.Int("fec", s.FEC),
		slog.Int("fec_unused", s.FECUnused),
		slog.String("mode", knownMode(s.Mode)),
		slog.Int("buffer_ms", s.Buffer),
		slog.String("frame_rate", knownFrameRate(s.FrameRate)),
		slog.Any("recv_gap_ms", threeAtMost(s.RecvGap)),
		slog.Any("show_gap_ms", threeAtMost(s.ShowGap)),
		slog.Int("skipped", s.Skipped),
		slog.Int("freezes", s.Freezes),
		slog.Int("freeze_ms", s.FreezeMs),
		slog.Int("queue_ms", s.Queue),
		slog.Int("estimate_kbps", s.Estimate))
}

// threeAtMost keeps the median, the 95th percentile and the most of what the browser sent.
func threeAtMost(values []float64) []float64 {
	return values[:min(len(values), 3)]
}

// logLate writes the frames the player's browser got or showed late, a line each.
func logLate(ctx context.Context, log *slog.Logger, sessionID string, frames []playerLateFrame) {
	for _, f := range frames[:min(len(frames), maxLateFrames)] {
		log.InfoContext(ctx, "the player's frame late",
			slog.String(fieldSessionID, sessionID),
			slog.Any("rtp", f.RTP),
			slog.Any("t", f.T),
			slog.Any("recv_gap_ms", f.RecvGap),
			slog.Any("show_gap_ms", f.ShowGap),
			slog.Any("shown_ms", f.Shown),
			slog.Int("skipped", f.Skipped))
	}
}
