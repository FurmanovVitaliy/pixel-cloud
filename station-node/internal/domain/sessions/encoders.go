package sessions

import (
	"context"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The browser is offered only the codecs the GPU encodes. The offer goes out before the session's
// container starts — the container starts on the player's keys, and they come over the stream —
// so the station asks the session image once, at its start, by the script session.sh builds its
// encoders by. A GPU without AV1 encoding has no vaav1enc: offered AV1 anyway, the browser that
// took it got the H.264 the container sent instead, and no picture.

const (
	// encodersScript prints the codecs the image encodes on the GPU it is given.
	encodersScript = "/opt/pixel-cloud/va-encoders.sh"
	encodersName   = "encoders"
	// encodersTimeout bounds one check: a cold image is read from disk first.
	encodersTimeout = time.Minute
	// encodersRetry is the pause before a check that failed is made again: the image may be
	// missing until the owner pulls it, or the docker daemon may not be up yet.
	encodersRetry = time.Minute
)

// knownCodecs are the names va-encoders.sh prints, in its order.
var knownCodecs = []string{"h264", "h265", "av1"}

// encoders is what the check found: codecs once it succeeded, err while it fails.
type encoders struct {
	mu     sync.Mutex
	known  bool
	codecs []string
	err    error
}

func (e *encoders) set(codecs []string, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.known, e.codecs, e.err = err == nil, codecs, err
}

func (e *encoders) get() (codecs []string, known bool, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	return e.codecs, e.known, e.err
}

// WithEncoders has the service find, at its start, the codecs the session image encodes on the
// station's GPU and tell them to found: a station that encodes on the GPU offers the browser
// only those.
func (s *Service) WithEncoders(found func(codecs []string)) *Service {
	s.encodersFound = found

	return s
}

// keepFindingEncoders checks the session image until a check succeeds.
func (s *Service) keepFindingEncoders(ctx context.Context) {
	for {
		checkCtx, cancel := context.WithTimeout(ctx, encodersTimeout)
		codecs, err := s.findEncoders(checkCtx)

		cancel()

		if ctx.Err() != nil {
			return
		}

		s.encoders.set(codecs, err)

		if err == nil {
			s.log.InfoContext(ctx, "the session image encodes on this GPU", slog.String("codecs", strings.Join(codecs, ",")))
			s.encodersFound(codecs)

			return
		}

		s.log.WarnContext(ctx, "the codecs the session image encodes are not known: the browser is offered all the config allows",
			slog.Any("error", err), slog.Duration("retry_in", s.encodersRetry))

		select {
		case <-ctx.Done():
			return
		case <-time.After(s.encodersRetry):
		}
	}
}

// findEncoders runs the session image's script as a session would run: the game's user, the
// render node and its group, no network, a read-only root.
func (s *Service) findEncoders(ctx context.Context) ([]string, error) {
	uid, gid := s.gameUser()
	devices := []string{s.cfg.RenderNode}
	name := s.cfg.ContainerPrefix + encodersName

	// A check that ran out of time leaves its container running when docker run is killed, and
	// its name would fail every check after it.
	_ = s.runner.Remove(ctx, name)

	out, err := s.runner.Output(ctx, ContainerSpec{
		Name:        name,
		Image:       s.cfg.Image,
		NetworkMode: NetworkNone,
		User:        strconv.Itoa(uid) + ":" + strconv.Itoa(gid),
		Groups:      deviceGroups(devices),
		Locked:      true,
		PidsLimit:   s.cfg.PidsLimit,
		Memory:      s.cfg.Memory,
		Devices:     devices,
		Entrypoint:  encodersScript,
		// GStreamer keeps its registry of plugins in the home directory, which only a session gets.
		Env: map[string]string{"HOME": "/tmp", "GST_REGISTRY": "/tmp/gst-registry.bin"},
	})
	if err != nil {
		return nil, err
	}

	return parseEncoders(out), nil
}

// parseEncoders keeps the codecs of the script's line that the station knows, in its order.
func parseEncoders(out string) []string {
	printed := strings.Split(strings.TrimSpace(out), ",")
	codecs := make([]string, 0, len(knownCodecs))

	for _, codec := range knownCodecs {
		if slices.Contains(printed, codec) {
			codecs = append(codecs, codec)
		}
	}

	return codecs
}

// encoderProblem is what the owner's panel is told of the check: nothing once the GPU encodes
// H.264, which every browser takes.
func (s *Service) encoderProblem() string {
	if s.encodersFound == nil {
		return ""
	}

	codecs, known, err := s.encoders.get()

	switch {
	case err != nil:
		return "the codecs the session image encodes are not known, the browser is offered all the config allows: " + err.Error()
	case known && !slices.Contains(codecs, "h264"):
		return "the session image encodes no H.264 on this GPU (VA-API): sessions cannot stream"
	}

	return ""
}

// encoderVersions adds the codecs the session image encodes, once known.
func (s *Service) encoderVersions(v map[string]string) {
	if codecs, known, _ := s.encoders.get(); known {
		v["encoders"] = strings.Join(codecs, ",")
	}
}
