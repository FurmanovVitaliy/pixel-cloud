package sessions

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// A session that fails sends the hub a report for the owner's panel: how it
// ended, the ends of its logs and what it ran on. The station runs on a computer of someone else,
// which the owner cannot look at; without the report a failure leaves nothing to read.

const (
	// earlyExit: a container that ends by itself sooner than this after the start is a failure even
	// with code 0 — a game that crashes at once closes the session as a quit does.
	earlyExit = 90 * time.Second
	// reportTail is how much of the end of each log goes; reportFiles how many logs.
	reportTail  = 24 << 10
	reportFiles = 12
	// reportTimeout bounds the send; a hub that does not answer loses the report.
	reportTimeout = 30 * time.Second

	// sysDRM is where the kernel tells of the GPUs.
	sysDRM = "/sys/class/drm"

	reasonStart = "start"
	reasonExit  = "exit"

	// kernelLog names the kernel's lines of the session's time in a report; no log of the session
	// is called so.
	kernelLog = "station-kernel.log"
	// kernelTimeout bounds the read of the journal.
	kernelTimeout = 10 * time.Second
)

// Report is a failed session as the station saw it; its logs are already without the players'
// names, addresses and tokens.
type Report struct {
	SessionID string
	Game      string
	Reason    string
	Detail    string
	ExitCode  int
	Ran       time.Duration
	Versions  map[string]string
	Files     []ReportFile
}

// ReportFile is the end of one log.
type ReportFile struct {
	Name string
	Tail []byte
}

// Reporter sends a report to the hub.
type Reporter interface {
	Report(ctx context.Context, r Report) error
}

// WithReports makes failed sessions send the hub a report.
func (s *Service) WithReports(r Reporter) *Service {
	s.reporter = r
	return s
}

// failedExit tells whether a container that ended by itself with code after ran is a failure.
func failedExit(code int, ran time.Duration) bool {
	return code > 0 || ran < earlyExit
}

// reportFailedStart reports a start that failed, unless the player or the hub called it off
// (stopping, or ctx, the service's, gone); one past launchTimeout is a failure.
func (s *Service) reportFailedStart(ctx context.Context, session *Session, stopping bool, err error) {
	if !stopping && ctx.Err() == nil {
		s.report(session, reasonStart, err.Error(), 0)
	}
}

// report sends the hub the report of a failed session. The session is released: its logs are the
// last session's, in cfg.LogsDir. Another session ending at the same moment may have replaced them.
func (s *Service) report(session *Session, reason, detail string, code int) {
	if s.reporter == nil {
		return
	}

	var ran time.Duration
	if !session.StartedAt.IsZero() {
		ran = time.Since(session.StartedAt)
	}

	files := readTails(s.cfg.LogsDir)
	if kernel := s.kernelLines(s.ctx, session.CreatedAt); len(kernel) > 0 {
		files = append(files, ReportFile{Name: kernelLog, Tail: []byte(redact(string(kernel)))})
	}

	r := Report{
		SessionID: session.ID, Game: session.GameName, Reason: reason, Detail: redact(detail),
		ExitCode: code, Ran: ran, Versions: s.versions(), Files: files,
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), reportTimeout)
	defer cancel()

	if err := s.reporter.Report(ctx, r); err != nil {
		s.log.Warn("failed to send the hub the report of a failed session",
			slog.String(fieldSessionID, session.ID), slog.Any("error", err))
	}
}

// readTails gives the end of each regular file of dir, the logs of the last session.
func readTails(dir string) []ReportFile {
	if dir == "" {
		return nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var files []ReportFile

	for _, e := range entries {
		if len(files) == reportFiles {
			break
		}

		if !e.Type().IsRegular() {
			continue
		}

		tail, err := readTail(filepath.Join(dir, e.Name()), reportTail)
		if err != nil || len(tail) == 0 {
			continue
		}

		files = append(files, ReportFile{Name: e.Name(), Tail: []byte(redact(string(tail)))})
	}

	return files
}

// kernelSignals are the kernel's lines the owner needs of a failed session: the GPU's faults and
// resets, the out-of-memory killer, a process's crash and a task that hung.
var kernelSignals = regexp.MustCompile(`(?i)amdgpu|nouveau|nvidia|i915|drm|gpu|oom|out of memory|killed process|segfault|traps:|general protection|blocked for more than`)

// readKernel gives the kernel's lines from since on that kernelSignals takes. The station reads the
// journal as a member of systemd-journal; without it, or without journalctl, nothing.
func readKernel(ctx context.Context, since time.Time) []byte {
	if since.IsZero() {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), kernelTimeout)
	defer cancel()

	sinceArg := "--since=@" + strconv.FormatInt(since.Unix(), 10)

	out, err := exec.CommandContext(ctx, "journalctl", "--dmesg", "--quiet", "--no-pager", "--output=short-iso", //nolint:gosec // G204: a fixed command; since is a number
		sinceArg).Output()
	if err != nil {
		return nil
	}

	return kernelLines(out, reportTail)
}

// kernelLines keeps the lines of out that kernelSignals takes, the last n bytes of them.
func kernelLines(out []byte, n int) []byte {
	var kept []byte

	for line := range bytes.Lines(out) {
		if kernelSignals.Match(line) {
			kept = append(kept, line...)
		}
	}

	if len(kept) > n {
		kept = kept[len(kept)-n:]
		if i := bytes.IndexByte(kept, '\n'); i >= 0 {
			kept = kept[i+1:]
		}
	}

	return kept
}

func readTail(path string, n int64) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // G304: a log the station kept of its own session
	if err != nil {
		return nil, err
	}

	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil { //coverage:ignore fstat of a file just opened
		return nil, err
	}

	if info.Size() > n {
		if _, err := f.Seek(info.Size()-n, io.SeekStart); err != nil { //coverage:ignore a regular file seeks within its size
			return nil, err
		}
	}

	return io.ReadAll(io.LimitReader(f, n))
}

// What redact takes out of a log before it leaves the station: secrets after their names, JWTs,
// mail addresses, the players' directory names, home paths and Steam ids; then IP addresses (ipv6Like,
// ipv4) and tokens and keys (tokenLike, base64Like).
var redactions = []struct {
	re   *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`(?i)\b([a-z_-]*(?:password|passwd|pwd|secret|token|api[_-]?key|auth[a-z]*|cookie|session[_-]?key|access[_-]?key|private[_-]?key))(["']?\s*[=:]\s*["']?)[^\s"',;&]+`), "$1$2<hidden>"},
	{regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*`), "<token>"},
	{regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`), "<email>"},
	{regexp.MustCompile(`\buser_\d+\b`), "user_<n>"},
	{regexp.MustCompile(`/home/[^/\s"']+`), "/home/<user>"},
	{regexp.MustCompile(`\b7656119\d{10}\b`), "<steamid>"},
}

// ipv4 is an IPv4 address; it goes after ipv6Like, which takes an IPv4 address inside IPv6 whole.
var ipv4 = regexp.MustCompile(`\b(?:\d{1,3}\.){3}\d{1,3}\b`)

// ipv6Like is a run an IPv6 address may be. It goes when net.ParseIP takes it, or, failing closed,
// when it has :: or three colons — a run that took its neighbor along (ip:2a01:4f8::1, an address
// with its port). A time of day (12:34:56.789) has neither; a C++ name (std::vector) has fewer than two
// groups of hex digits.
var ipv6Like = regexp.MustCompile(`[0-9A-Fa-f]*(?::[0-9A-Fa-f]*){2,}(?:\.\d{1,3}){0,3}`)

// tokenLike is an unbroken run of letters and digits as long as a key: one when it mixes them, as
// words do not. base64Like is a run of base64 or base64url: one when it has upper and lower case
// letters and digits, as file names and paths seldom do.
var (
	tokenLike  = regexp.MustCompile(`[A-Za-z0-9]{24,}`)
	base64Like = regexp.MustCompile(`[A-Za-z0-9+/_=-]{24,}`)
)

func redact(s string) string {
	for _, r := range redactions {
		s = r.re.ReplaceAllString(s, r.with)
	}

	s = ipv6Like.ReplaceAllStringFunc(s, func(run string) string {
		if isIPv6(run) {
			return "<ip>"
		}

		return run
	})
	s = ipv4.ReplaceAllString(s, "<ip>")

	s = tokenLike.ReplaceAllStringFunc(s, func(run string) string {
		if hasDigit(run) && strings.IndexFunc(run, isLetter) >= 0 {
			return "<token>"
		}

		return run
	})

	return base64Like.ReplaceAllStringFunc(s, func(run string) string {
		if hasDigit(run) && strings.IndexFunc(run, unicode.IsUpper) >= 0 && strings.IndexFunc(run, unicode.IsLower) >= 0 &&
			!hasWordSegment(run) {
			return "<token>"
		}

		return run
	})
}

// hasWordSegment tells a path from base64: a path has a segment between slashes of lower case
// letters alone, a name such as steamapps; base64 seldom does.
func hasWordSegment(run string) bool {
	if !strings.Contains(run, "/") {
		return false
	}

	for seg := range strings.SplitSeq(run, "/") {
		if len(seg) >= 3 && strings.IndexFunc(seg, func(r rune) bool { return r < 'a' || r > 'z' }) < 0 {
			return true
		}
	}

	return false
}

// isIPv6 tells an IPv6 address in a run of ipv6Like: two groups of hex digits at least, and one
// that net.ParseIP takes, or :: or three colons — failing closed.
func isIPv6(run string) bool {
	groups := 0

	for g := range strings.SplitSeq(strings.Split(run, ".")[0], ":") {
		if g != "" {
			groups++
		}
	}

	colons := strings.Count(run, ":")

	return groups >= 2 && (net.ParseIP(run) != nil || strings.Contains(run, "::") || colons >= 3)
}

func hasDigit(s string) bool { return strings.ContainsAny(s, "0123456789") }

func isLetter(r rune) bool { return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' }

// versions are what the session ran on: the station's binary, the session image, the kernel and
// the GPU's driver.
func (s *Service) versions() map[string]string {
	v := map[string]string{"station": s.binaryVersion(), "image": s.cfg.Image}
	if s.modes != nil {
		v["mode"] = string(s.modes.Get())
	}

	if kernel, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		v["kernel"] = strings.TrimSpace(string(kernel))
	}

	if s.cfg.CardNode != "" {
		gpuVersions(v, sysDRM, s.cfg.CardNode)
	}

	s.encoderVersions(v)

	return v
}

// gpuVersions adds the driver and the vendor:device of the GPU of card, as drm (sysfs's DRM
// class) tells of it.
func gpuVersions(v map[string]string, drm, card string) {
	device := filepath.Join(drm, filepath.Base(card), "device")
	if driver, err := os.Readlink(filepath.Join(device, "driver")); err == nil {
		v["gpu_driver"] = filepath.Base(driver)
	}

	vendor, _ := os.ReadFile(filepath.Join(device, "vendor"))                //nolint:gosec // G304: the GPU's sysfs entry
	if id, err := os.ReadFile(filepath.Join(device, "device")); err == nil { //nolint:gosec // G304: likewise
		v["gpu"] = strings.TrimSpace(string(vendor)) + ":" + strings.TrimSpace(string(id))
	}
}

// stationBinary is the start of the sha256 of the station's binary: the station has no version of
// its own, its release is the binary the owner signed.
var stationBinary = sync.OnceValue(func() string {
	path, err := os.Executable()
	if err != nil { //coverage:ignore a running binary always has its path on Linux
		return ""
	}

	f, err := os.Open(path) //nolint:gosec // G304: the station's own binary
	if err != nil {         //coverage:ignore the binary replaced by an update while it runs
		return ""
	}

	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil { //coverage:ignore the disk failing under the station
		return ""
	}

	return hex.EncodeToString(h.Sum(nil))[:12]
})
