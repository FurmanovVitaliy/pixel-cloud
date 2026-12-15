package panel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/FurmanovVitaliy/pixel-cloud/owner/internal/domain/registry"
)

// Long work (a backup, publishing) runs in the panel's process, one at a time; the page polls
// its log. It outlives the request that started it.

const (
	maxJobOutput = 1 << 20
	jobTimeout   = time.Hour
)

// job is what the page shows of the current job.
type job struct {
	Name   string
	Output string
	Done   bool
	Err    string
	// Note is what the job made, said when it is done.
	Note string
}

// tailBuffer keeps the last maxJobOutput bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.buf = append(b.buf, p...)
	if len(b.buf) > 2*maxJobOutput {
		b.buf = append(b.buf[:0:0], b.buf[len(b.buf)-maxJobOutput:]...)
	}

	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	if len(b.buf) > maxJobOutput {
		return string(b.buf[len(b.buf)-maxJobOutput:])
	}

	return string(b.buf)
}

type runningJob struct {
	name string
	out  tailBuffer
	mu   sync.Mutex
	done bool
	err  error
	note string
}

// startJob runs work in the background unless a job runs already.
func (s *Server) startJob(name string, work func(ctx context.Context, out io.Writer) (string, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.job != nil {
		s.job.mu.Lock()
		running := !s.job.done
		s.job.mu.Unlock()

		if running {
			return errors.New("a job is running: " + s.job.name)
		}
	}

	j := &runningJob{name: name}
	s.job = j

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
		defer cancel()

		note, err := work(ctx, &j.out)

		e := entry{Action: name}
		if err != nil {
			e.Error = err.Error()
		}

		if jerr := s.journal.add(e); jerr != nil {
			_, _ = j.out.Write([]byte("\nthe journal was not written: " + jerr.Error() + "\n"))
		}

		j.mu.Lock()
		j.done, j.err, j.note = true, err, note
		j.mu.Unlock()
	}()

	return nil
}

// currentJob is the latest job, running or done.
func (s *Server) currentJob() job {
	s.mu.Lock()
	j := s.job
	s.mu.Unlock()

	if j == nil {
		return job{Done: true}
	}

	j.mu.Lock()
	defer j.mu.Unlock()

	view := job{Name: j.name, Output: j.out.String(), Done: j.done, Note: j.note}
	if j.err != nil {
		view.Err = j.err.Error()
	}

	return view
}

func (s *Server) jobPart(w http.ResponseWriter, r *http.Request) {
	s.part(w, "job", s.currentJob())
}

// start answers a form that starts a job: the job's log, or why it did not start.
func (s *Server) start(w http.ResponseWriter, name string, work func(ctx context.Context, out io.Writer) (string, error)) {
	if err := s.startJob(name, work); err != nil {
		s.part(w, "error", err.Error())
		return
	}

	s.part(w, "job", s.currentJob())
}

func (s *Server) backupRun(w http.ResponseWriter, r *http.Request) {
	s.start(w, "backup", func(ctx context.Context, out io.Writer) (string, error) {
		return "", s.dir.Backup(ctx, out)
	})
}

func (s *Server) publishPage(w http.ResponseWriter, r *http.Request) {
	s.show(w, "publish", map[string]any{"Job": s.currentJob()})
}

// publish runs deploy/vps/owner/publish.sh from the settings' checkout. The session image is
// recorded in the owner's directory; the station and the TV app are built
// and signed on this PC first.
func (s *Server) publish(what string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		settings, err := s.publishSettings(what)
		if err != nil {
			s.part(w, "error", err.Error())
			return
		}

		s.start(w, "publish "+what, s.publishWork(settings, what))
	}
}

// startPublish starts publishing what as a job, as the Publish page does.
func (s *Server) startPublish(what string) error {
	settings, err := s.publishSettings(what)
	if err != nil {
		return err
	}

	return s.startJob("publish "+what, s.publishWork(settings, what))
}

func (s *Server) publishWork(settings registry.Settings, what string) func(ctx context.Context, out io.Writer) (string, error) {
	return func(ctx context.Context, out io.Writer) (string, error) {
		// The image to sign comes from a file of the owner's, not from the log: the log
		// carries what the VPS and its registry print.
		imageFile, err := os.CreateTemp(s.dir.Path(), "image-*")
		if err != nil {
			return "", err
		}

		_ = imageFile.Close()
		defer func() { _ = os.Remove(imageFile.Name()) }()

		cmd := publishCommand(ctx, settings, what, imageFile.Name(), s.dir.Path())

		cmd.Stdout, cmd.Stderr = out, out
		if runErr := cmd.Run(); runErr != nil {
			return "", runErr
		}

		switch what {
		case "services":
			return "The services run the new version.", nil
		case "station":
			return "The stations take the new version within an hour.", nil
		case "tv":
			return "The televisions offer the new version in the library.", nil
		}

		image, err := sessionImage(imageFile.Name())
		if err != nil {
			return "", err
		}

		if err := s.dir.SetImage(image); err != nil {
			return "", err
		}

		return image, nil
	}
}

// publishSettings are the settings publish.sh needs for what, or what is missing.
func (s *Server) publishSettings(what string) (registry.Settings, error) {
	settings, err := s.dir.Settings()
	if err != nil {
		return settings, err
	}

	if settings.Repo == "" || settings.VPS == "" {
		return settings, errors.New("set the repository and the VPS in the settings first")
	}

	if what == "station" && settings.Site == "" {
		return settings, errors.New("set the site in the settings first: the station enrolls through it")
	}

	if what == "tv" && settings.Site == "" {
		return settings, errors.New("set the site in the settings first: the TV app talks to it")
	}

	if what == "tv" {
		props := filepath.Join(s.dir.Path(), "tv-signing.properties")
		if _, statErr := os.Stat(props); statErr != nil {
			return settings, errors.New("no TV signing key: run tv-native/make-signing-key.sh first")
		}
	}

	return settings, nil
}

// publishCommand is publish.sh from the settings' checkout. It runs without a terminal and
// without askpass: ssh that would ask for a passphrase or a host key fails at once, into the
// job's log, instead of asking on the terminal the panel was started from.
func publishCommand(ctx context.Context, settings registry.Settings, what, imageFile, ownerDir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, filepath.Join(settings.Repo, "deploy", "vps", "owner", "publish.sh"), what, settings.VPS) //nolint:gosec // internal command and args, not user-controlled
	cmd.Dir = settings.Repo

	env := []string{"SSH_ASKPASS_REQUIRE=never", "PIXEL_CLOUD_IMAGE_FILE=" + imageFile, "PIXEL_CLOUD_SITE=" + settings.Site}
	// The key make-signing-key.sh writes beside the owner's other keys. publish.sh also
	// falls back to that path, so a panel that has not been rebuilt still finds it.
	if what == "tv" {
		env = append(env, "ANDROID_SIGNING_PROPERTIES="+filepath.Join(ownerDir, "tv-signing.properties"))
	}

	cmd.Env = append(os.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	return cmd
}

// sessionImage is the image publish.sh session wrote to file: one line, pinned by digest.
func sessionImage(file string) (string, error) {
	data, err := os.ReadFile(file) //nolint:gosec // owner/peer config path, not external input
	if err != nil {
		return "", err
	}

	image, ok := strings.CutSuffix(string(data), "\n")
	if !ok || strings.ContainsAny(image, "\n\r \t") {
		return "", errors.New("publish.sh did not write the session image as one line")
	}

	if err := trust.CheckPinned(image); err != nil {
		return "", fmt.Errorf("publish.sh wrote the session image %q: %w", image, err)
	}

	return image, nil
}
