package docker

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A locked session container runs as the game's user, without capabilities or a way to gain
// privileges, on a read-only root and with its processes capped.
func TestRunArgs_LockedContainer(t *testing.T) {
	t.Parallel()

	args := runArgs(sessions.ContainerSpec{
		Name: "pixel-cloud-session-1", Image: "img", NetworkMode: "none",
		User: "990:990", Groups: []string{"989", "105"}, Locked: true, PidsLimit: 8192, Memory: "8g",
		Devices: []string{"/dev/dri/renderD128"},
		Mounts:  []sessions.Mount{{Source: "/g", Target: "/game", ReadOnly: true}},
		Env:     map[string]string{"B": "2", "A": "1"},
	})

	assert.Equal(t, []string{
		"run", "--detach", "--rm", "--name", "pixel-cloud-session-1",
		"--network", "none",
		"--user", "990:990", "--group-add", "989", "--group-add", "105",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only", "--tmpfs", "/tmp",
		"--pids-limit", "8192", "--memory", "8g",
		"--device", "/dev/dri/renderD128",
		"--mount", `type=bind,"src=/g","dst=/game",readonly`,
		"--env", "A=1", "--env", "B=2",
		"img",
	}, args)
}

// A container that replaces what the image runs: the entrypoint goes before the image, its
// arguments after.
func TestRunArgs_EntrypointAndArgs(t *testing.T) {
	t.Parallel()

	args := runArgs(sessions.ContainerSpec{Name: "c", Image: "img", Entrypoint: "chmod", Args: []string{"-R", "g+rwX", "/data"}})

	assert.Equal(t, []string{"run", "--detach", "--rm", "--name", "c", "--entrypoint", "chmod", "img", "-R", "g+rwX", "/data"}, args)

	// A locked container keeps only the capabilities it names.
	args = runArgs(sessions.ContainerSpec{Name: "c", Image: "img", Locked: true, Caps: []string{"CHOWN"}})
	assert.Equal(t, []string{
		"run", "--detach", "--rm", "--name", "c",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only", "--tmpfs", "/tmp", "--cap-add", "CHOWN", "img",
	}, args)
}

// The steam mode's session: not locked, with /dev/shm, the security options and the
// resolvers as given.
func TestRunArgs_SteamSession(t *testing.T) {
	t.Parallel()

	args := runArgs(sessions.ContainerSpec{
		Name: "s", Image: "img", NetworkMode: "bridge", ShmSize: "1g",
		SecurityOpts: []string{"seccomp=unconfined", "systempaths=unconfined"},
		DNS:          []string{"127.0.0.1"},
	})

	assert.Equal(t, []string{
		"run", "--detach", "--rm", "--name", "s", "--network", "bridge",
		"--shm-size", "1g",
		"--security-opt", "seccomp=unconfined", "--security-opt", "systempaths=unconfined",
		"--dns", "127.0.0.1",
		"img",
	}, args)
}

// Event nodes published after the container starts are not on the --device list.
func TestRunArgs_DeviceCgroupRule(t *testing.T) {
	t.Parallel()

	args := runArgs(sessions.ContainerSpec{
		Name: "s", Image: "img",
		Devices:     []string{"/dev/pcuinput-session-1:/dev/uinput"},
		DeviceRules: []string{"c 13:* rwm"},
	})

	assert.Equal(t, []string{
		"run", "--detach", "--rm", "--name", "s",
		"--device", "/dev/pcuinput-session-1:/dev/uinput",
		"--device-cgroup-rule", "c 13:* rwm",
		"img",
	}, args)
}

// An overlay is an anonymous volume docker mounts with overlayfs; its options, commas and all, are
// one quoted field of --mount, and so is a target with spaces.
func TestRunArgs_OverlayMount(t *testing.T) {
	t.Parallel()

	args := runArgs(sessions.ContainerSpec{Name: "s", Image: "img", Mounts: []sessions.Mount{{
		Source:  "/lib/steamapps/common/the witcher 2",
		Target:  "/lib/steamapps/common/the witcher 2",
		Overlay: &sessions.Overlay{Upper: "/s/overlay/app-0/upper", Work: "/s/overlay/app-0/work"},
	}}})

	assert.Contains(t, args, `type=volume,"dst=/lib/steamapps/common/the witcher 2",volume-driver=local,volume-opt=type=overlay,volume-opt=device=overlay,`+
		`"volume-opt=o=lowerdir=/lib/steamapps/common/the witcher 2,upperdir=/s/overlay/app-0/upper,workdir=/s/overlay/app-0/work"`)
	assert.NotContains(t, args, "--volume")
}

// An unprivileged container drops every capability and gains none, its root file system still
// writable: the steam mode's Steam writes its own.
func TestRunArgs_Unprivileged(t *testing.T) {
	t.Parallel()

	args := runArgs(sessions.ContainerSpec{Name: "s", Image: "img", Unprivileged: true})

	assert.Equal(t, []string{
		"run", "--detach", "--rm", "--name", "s",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"img",
	}, args)
}

// A locked container is an unprivileged one too, its flags once.
func TestRunArgs_LockedIsUnprivilegedOnce(t *testing.T) {
	t.Parallel()

	args := runArgs(sessions.ContainerSpec{Name: "s", Image: "img", Locked: true, Unprivileged: true})

	assert.Equal(t, []string{
		"run", "--detach", "--rm", "--name", "s",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--read-only", "--tmpfs", "/tmp",
		"img",
	}, args)
}

// A path with a comma or a quote stays one field of --mount, which docker reads as CSV.
func TestBindMount_QuotesThePath(t *testing.T) {
	t.Parallel()

	assert.Equal(t, `type=bind,"src=/games/A, ""B""","dst=/game"`, bindMount(sessions.Mount{Source: `/games/A, "B"`, Target: "/game"}))
}

// Run refuses an image that docker would take for a flag and an overlay whose directory would
// add options to the kernel's: a Steam app's folder is named by its publisher.
func TestRun_RefusesWhatDockerWouldReadAsSomethingElse(t *testing.T) {
	t.Parallel()

	overlay := func(source string) sessions.ContainerSpec {
		return sessions.ContainerSpec{Name: "s", Image: "img", Mounts: []sessions.Mount{{
			Source: source, Target: "/lib/game",
			Overlay: &sessions.Overlay{Upper: "/s/upper", Work: "/s/work"},
		}}}
	}

	for name, spec := range map[string]sessions.ContainerSpec{
		"an image like a flag":      {Name: "s", Image: "--privileged"},
		"no image":                  {Name: "s"},
		"a comma in an overlay":     overlay("/lib/game,lowerdir=/"),
		"a colon in an overlay":     overlay("/lib/game:/"),
		"a backslash in an overlay": overlay(`/lib/game\,x`),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// A runner that would fail at once if it ran anything.
			_, err := (&Runner{binary: "/nonexistent/docker"}).Run(context.Background(), spec)
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "/nonexistent/docker", "refused before docker runs")
		})
	}

	require.NoError(t, checkSpec(overlay("/lib/steamapps/common/the witcher 2")), "spaces and the like are a path")
}

// A docker that does not answer fails the check.
func TestProbe_ADockerThatDoesNotAnswer(t *testing.T) {
	t.Parallel()

	require.Error(t, (&Runner{binary: "/nonexistent/docker"}).Probe(context.Background()))
}

// Output runs the container in the foreground, never pulls the image, and gives what it printed;
// a container that fails is the error, and so is a spec docker would read as something else.
func TestOutput(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	args := filepath.Join(dir, "args")
	fake := func(name, body string) *Runner {
		path := filepath.Join(dir, name)
		script := "#!/bin/sh\nfor a; do echo \"$a\"; done > " + args + "\n" + body + "\n"
		require.NoError(t, os.WriteFile(path, []byte(script), 0o700))

		return &Runner{binary: path}
	}

	out, err := fake("docker", "echo h264,h265").Output(context.Background(),
		sessions.ContainerSpec{Name: "probe", Image: "img", NetworkMode: "none", Entrypoint: "/e.sh"})
	require.NoError(t, err)
	assert.Equal(t, "h264,h265\n", out)

	given, err := os.ReadFile(args)
	require.NoError(t, err)
	assert.Equal(t, "run\n--pull\nnever\n--rm\n--name\nprobe\n--network\nnone\n--entrypoint\n/e.sh\nimg\n", string(given))

	_, err = fake("failing", "echo 'no such image' >&2; exit 125").Output(context.Background(),
		sessions.ContainerSpec{Name: "probe", Image: "img"})
	require.ErrorContains(t, err, "no such image")

	_, err = (&Runner{binary: "/nonexistent/docker"}).Output(context.Background(),
		sessions.ContainerSpec{Name: "probe", Image: "--privileged"})
	require.Error(t, err)
	assert.NotContains(t, err.Error(), "/nonexistent/docker", "refused before docker runs")
}
