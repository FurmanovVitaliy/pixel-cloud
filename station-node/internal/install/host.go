package install

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Host is the machine the commands change. DryRun prints the commands instead of running
// them and writes files under Root, so a layout can be checked without root.
type Host struct {
	Root   string
	DryRun bool
	In     *bufio.Reader
	Out    io.Writer
	// checkFunc answers check in place of the command, runFunc gives a dry run's result; tests
	// set them.
	checkFunc func(name string, args ...string) bool
	runFunc   func(name string, args ...string) error
	// client asks the site; nil is http.DefaultClient. Tests give their TLS server's.
	client *http.Client
}

func (h *Host) httpClient() *http.Client {
	if h.client != nil {
		return h.client
	}

	return http.DefaultClient
}

// NewHost creates a host.
func NewHost(root string, dryRun bool) *Host {
	return &Host{Root: root, DryRun: dryRun, In: bufio.NewReader(os.Stdin), Out: os.Stdout}
}

// path places an absolute path under Root.
func (h *Host) path(p string) string {
	return filepath.Join(h.Root, p)
}

func (h *Host) say(format string, args ...any) {
	_, _ = fmt.Fprintf(h.Out, format+"\n", args...)
}

// run runs a command, its output going to the user.
func (h *Host) run(name string, args ...string) error {
	if h.DryRun {
		h.say("[dry-run] %s %s", name, strings.Join(args, " "))

		if h.runFunc != nil {
			return h.runFunc(name, args...)
		}

		return nil
	}

	//nolint:gosec // G204: the command and its arguments are the station's own, not user input
	cmd := exec.CommandContext(context.Background(), name, args...)

	cmd.Stdout, cmd.Stderr = h.Out, h.Out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}

	return nil
}

// check runs a command quietly and tells whether it succeeded; in a dry run it is not run.
func (h *Host) check(name string, args ...string) bool {
	if h.checkFunc != nil {
		return h.checkFunc(name, args...)
	}

	if h.DryRun {
		return true
	}

	//nolint:gosec // G204: the command and its arguments are the station's own, not user input
	return exec.CommandContext(context.Background(), name, args...).Run() == nil
}

func (h *Host) output(name string, args ...string) (string, error) {
	//nolint:gosec // G204: the command and its arguments are the station's own, not user input
	out, err := exec.CommandContext(context.Background(), name, args...).Output()
	return strings.TrimSpace(string(out)), err
}

func (h *Host) writeFile(p string, data []byte, mode os.FileMode) error {
	p = h.path(p)
	//nolint:gosec // G301: the installer creates system directories with the usual 0755 mode
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}

	//nolint:gosec // G703: the installer writes the system files it names, as root
	if err := os.WriteFile(p, data, mode); err != nil {
		return err
	}

	return os.Chmod(p, mode)
}

func (h *Host) remove(p string) error {
	if err := os.RemoveAll(h.path(p)); err != nil {
		return err
	}

	return nil
}

func (h *Host) exists(p string) bool {
	_, err := os.Stat(h.path(p))
	return err == nil
}

// ask prints the question and returns the answer, or def for an empty one.
func (h *Host) ask(question, def string) string {
	if def != "" {
		_, _ = fmt.Fprintf(h.Out, "%s [%s]: ", question, def)
	} else {
		_, _ = fmt.Fprintf(h.Out, "%s: ", question)
	}

	line, _ := h.In.ReadString('\n')
	if line = strings.TrimSpace(line); line != "" {
		return line
	}

	return def
}

func (h *Host) confirm(question string) bool {
	answer := strings.ToLower(h.ask(question+" (y/N)", ""))
	return answer == "y" || answer == "yes"
}
