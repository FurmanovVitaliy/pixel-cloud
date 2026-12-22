package docker

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
)

const defaultBinary = "docker"

// Runner implements the session container runner on top of the docker CLI.
type Runner struct {
	binary string
}

// NewRunner creates a runner.
func NewRunner() *Runner {
	return &Runner{binary: defaultBinary}
}

// Run starts the container detached; it is removed by docker when it exits.
func (r *Runner) Run(ctx context.Context, spec sessions.ContainerSpec) (string, error) {
	if err := checkSpec(spec); err != nil {
		return "", err
	}

	out, err := r.exec(ctx, runArgs(spec)...)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(out), nil
}

// Output runs the container to its end and gives what it printed; docker removes it. An image the
// daemon does not have is an error, not a pull: it checks the image the station runs.
func (r *Runner) Output(ctx context.Context, spec sessions.ContainerSpec) (string, error) {
	if err := checkSpec(spec); err != nil {
		return "", err
	}

	return r.exec(ctx, append([]string{"run", "--pull", "never"}, containerArgs(spec)...)...)
}

// Probe reports whether the docker daemon answers.
func (r *Runner) Probe(ctx context.Context) error {
	_, err := r.exec(ctx, "version", "--format", "{{.Server.Version}}")

	return err
}

// Wait blocks until the container exits. A container that is already gone counts as exited.
func (r *Runner) Wait(ctx context.Context, containerID string) error {
	_, err := r.WaitExit(ctx, containerID)
	return err
}

// WaitExit blocks until the container exits and gives its exit code; -1 when docker does not
// tell it, as for a container already gone.
func (r *Runner) WaitExit(ctx context.Context, containerID string) (int, error) {
	out, err := r.exec(ctx, "wait", containerID)
	if err != nil {
		if isNoSuchContainer(err) {
			return -1, nil
		}

		return -1, err
	}

	code, convErr := strconv.Atoi(strings.TrimSpace(out))
	if convErr != nil {
		return -1, nil //nolint:nilerr // the container exited; only its code is unknown
	}

	return code, nil
}

// Stop stops the container, waiting up to timeout; a missing container is not an error.
func (r *Runner) Stop(ctx context.Context, containerID string, timeout time.Duration) error {
	_, err := r.exec(ctx, "stop", "--time", strconv.Itoa(int(timeout.Seconds())), containerID)
	if err != nil && isNoSuchContainer(err) {
		return nil
	}

	return err
}

// Remove kills and removes the container by id or name.
func (r *Runner) Remove(ctx context.Context, container string) error {
	// Its anonymous volumes, the overlays of a steam session, go with it.
	_, err := r.exec(ctx, "rm", "--force", "--volumes", container)
	if err != nil && isNoSuchContainer(err) {
		return nil
	}

	return err
}

// RemoveByPrefix kills and removes every container whose name starts with prefix and
// returns their names.
func (r *Runner) RemoveByPrefix(ctx context.Context, prefix string) ([]string, error) {
	out, err := r.exec(ctx, "ps", "--all", "--filter", "name=^"+prefix, "--format", "{{.Names}}")
	if err != nil {
		return nil, err
	}

	var removed []string

	for name := range strings.FieldsSeq(out) {
		// The filter matches anywhere in the name on some docker versions.
		if !strings.HasPrefix(name, prefix) {
			continue
		}

		if err := r.Remove(ctx, name); err != nil {
			return removed, err
		}

		removed = append(removed, name)
	}

	return removed, nil
}

func (r *Runner) exec(ctx context.Context, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer

	//nolint:gosec // G204: the command and its arguments are the station's own, not user input
	cmd := exec.CommandContext(ctx, r.binary, args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}

	return stdout.String(), nil
}

// runArgs starts the container detached.
func runArgs(spec sessions.ContainerSpec) []string {
	return append([]string{"run", "--detach"}, containerArgs(spec)...)
}

// containerArgs are the arguments of docker run after its mode: the container, removed when it exits.
//
//nolint:gocyclo // refactor: split when the station is refactored
func containerArgs(spec sessions.ContainerSpec) []string {
	args := []string{"--rm", "--name", spec.Name}
	if spec.NetworkMode != "" {
		args = append(args, "--network", spec.NetworkMode)
	}

	if spec.User != "" {
		args = append(args, "--user", spec.User)
	}

	for _, group := range spec.Groups {
		args = append(args, "--group-add", group)
	}

	if spec.Locked || spec.Unprivileged {
		args = append(args, "--cap-drop", "ALL", "--security-opt", "no-new-privileges")
	}

	if spec.Locked {
		args = append(args, "--read-only", "--tmpfs", "/tmp")
	}

	for _, capability := range spec.Caps {
		args = append(args, "--cap-add", capability)
	}

	if spec.PidsLimit > 0 {
		args = append(args, "--pids-limit", strconv.Itoa(spec.PidsLimit))
	}

	if spec.Memory != "" {
		args = append(args, "--memory", spec.Memory)
	}

	if spec.Entrypoint != "" {
		args = append(args, "--entrypoint", spec.Entrypoint)
	}

	for _, device := range spec.Devices {
		args = append(args, "--device", device)
	}

	for _, rule := range spec.DeviceRules {
		args = append(args, "--device-cgroup-rule", rule)
	}

	if spec.ShmSize != "" {
		args = append(args, "--shm-size", spec.ShmSize)
	}

	for _, opt := range spec.SecurityOpts {
		args = append(args, "--security-opt", opt)
	}

	for _, server := range spec.DNS {
		args = append(args, "--dns", server)
	}

	for _, m := range spec.Mounts {
		if m.Overlay != nil {
			args = append(args, "--mount", overlayMount(m))
			continue
		}

		args = append(args, "--mount", bindMount(m))
	}

	// Sorted so that the command line is stable.
	names := make([]string, 0, len(spec.Env))
	for name := range spec.Env {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		args = append(args, "--env", name+"="+spec.Env[name])
	}

	return append(append(args, spec.Image), spec.Args...)
}

// checkSpec refuses what docker would read other than meant: an image that looks like a flag, and
// an overlay's directory with a character that ends a path in the kernel's overlay options, which
// would add options of its own (a Steam app's folder is named by its publisher).
func checkSpec(spec sessions.ContainerSpec) error {
	if spec.Image == "" || strings.HasPrefix(spec.Image, "-") {
		return fmt.Errorf("session image %q is not an image", spec.Image)
	}

	for _, m := range spec.Mounts {
		if m.Overlay == nil {
			continue
		}

		for _, dir := range []string{m.Source, m.Overlay.Upper, m.Overlay.Work} {
			if strings.ContainsAny(dir, `,:\`) {
				return fmt.Errorf("%w: %q", errOverlayPath, dir)
			}
		}
	}

	return nil
}

// errOverlayPath is a directory the kernel's overlay options cannot carry.
var errOverlayPath = errors.New("the directory cannot be laid over: its name holds a comma, a colon or a backslash")

// bindMount mounts a directory of the host. Unlike --volume, a bind --mount fails when its source
// is missing instead of making it: --volume once made a game's directory, empty and owned by root,
// in the owner's library while the game was being moved there.
func bindMount(m sessions.Mount) string {
	fields := []string{"type=bind", csvField("src=" + m.Source), csvField("dst=" + m.Target)}
	if m.ReadOnly {
		fields = append(fields, "readonly")
	}

	return strings.Join(fields, ",")
}

// csvField quotes a field of --mount, which docker reads as CSV: a path may hold commas or quotes.
func csvField(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// overlayMount is an anonymous volume docker mounts as an overlay; --rm removes it with the
// container. --mount is CSV: a field with commas or quotes is quoted, its quotes doubled.
func overlayMount(m sessions.Mount) string {
	field := csvField
	options := "o=lowerdir=" + m.Source + ",upperdir=" + m.Overlay.Upper + ",workdir=" + m.Overlay.Work

	return strings.Join([]string{
		"type=volume", field("dst=" + m.Target), "volume-driver=local",
		"volume-opt=type=overlay", "volume-opt=device=overlay", field("volume-opt=" + options),
	}, ",")
}

func isNoSuchContainer(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "no such container")
}
