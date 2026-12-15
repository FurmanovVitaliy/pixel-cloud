package sessions

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A log leaves the station without the players' names, addresses and tokens.
func TestRedact(t *testing.T) {
	t.Parallel()

	in := "user_42 at /home/alice/.steam from 198.51.100.20 and fe80::1:2:3:4, " +
		"steam 76561198012345678, mail anna@example.org, token " + "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789abcdEFGH" +
		", session 2b5a6f2e-0000-4000-8000-000000000001"
	out := redact(in)

	for _, gone := range []string{"user_42", "alice", "198.51.100.20", "fe80::1:2:3:4", "76561198012345678", "anna@example.org", "AbCdEfGh"} {
		assert.NotContains(t, out, gone)
	}

	assert.Contains(t, out, "2b5a6f2e-0000-4000-8000-000000000001", "the session's id is no secret")

	for _, kept := range []string{
		"/opt/steam/steamapps/common/The Witcher 2/bin/witcher2_launcher_linux_x64_release_build",
		"gamescope: [12:34:56.789] vblank 16.67 ms",
		"wine: std::vector<int> at 0x7f00",
		"err:module:import_dll Library d3dx9_43.dll not found",
		"wine: Unhandled page fault on read access to 0000000000000000 at address 00007FFF1234",
		"libgstva.so: vah265enc0: bitrate=25000",
	} {
		assert.Equal(t, kept, redact(kept), "a log line stays readable")
	}

	for in, want := range map[string]string{
		"steam: password=hunter2 ok":                   "steam: password=<hidden> ok",
		`{"access_token": "abc.def"}`:                  `{"access_token": "<hidden>"}`,
		"Authorization: Bearer x":                      "Authorization: <hidden> x",
		"jwt eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.sig": "jwt <token>",
		"from 2a01:4f8::1 and ::ffff:10.0.0.1":         "from <ip> and <ip>",
		"ip:2a01:4f8::1 end":                           "ip<ip> end",
		"peer 2a01:4f8::1: closed":                     "peer <ip> closed",
		"peer 2a01:4f8::1:51234 closed":                "peer <ip> closed",
		"peer [2a01:4f8:c0c:1::2]:3478":                "peer [<ip>]:3478",
		"key Ab3-_xY9+zQ/kL0pWm7=Tn5vR2sU8oP4":         "key <token>",
	} {
		assert.Equal(t, want, redact(in), in)
	}
}

// A failure is a code other than 0, or an end sooner than earlyExit; the kill of a stop (-1 from
// a container already gone) counts only when early.
func TestFailedExit(t *testing.T) {
	t.Parallel()

	assert.True(t, failedExit(1, time.Hour))
	assert.True(t, failedExit(0, time.Second))
	assert.False(t, failedExit(0, time.Hour))
	assert.False(t, failedExit(-1, time.Hour))
}

// Each log goes as its end, at most reportTail of it.
func TestReadTails(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	big := make([]byte, reportTail+100)

	for i := range big {
		big[i] = 'a'
	}

	copy(big[len(big)-4:], "last")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "session.log"), big, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "empty.log"), nil, 0o600))
	require.NoError(t, os.Mkdir(filepath.Join(dir, "sub"), 0o700))

	files := readTails(dir)
	require.Len(t, files, 1)
	assert.Equal(t, "session.log", files[0].Name)
	assert.Len(t, files[0].Tail, reportTail)
	assert.Equal(t, "last", string(files[0].Tail[reportTail-4:]))
}

// Of the kernel's lines only the GPU's, the out-of-memory killer's and the crashes go, the last of
// them first to stay, whole lines only.
func TestKernelLines(t *testing.T) {
	t.Parallel()

	out := []byte("usb 1-1: new device\n" +
		"amdgpu 0000:03:00.0: ring gfx timeout\n" +
		"wlan0: associated\n" +
		"Out of memory: Killed process 4242 (game.exe)\n" +
		"game.exe[4242]: segfault at 0 ip 0 sp 0 error 4\n")

	assert.Equal(t, "amdgpu 0000:03:00.0: ring gfx timeout\n"+
		"Out of memory: Killed process 4242 (game.exe)\n"+
		"game.exe[4242]: segfault at 0 ip 0 sp 0 error 4\n", string(kernelLines(out, reportTail)))
	assert.Equal(t, "game.exe[4242]: segfault at 0 ip 0 sp 0 error 4\n", string(kernelLines(out, 60)))
	assert.Empty(t, kernelLines([]byte("wlan0: associated\n"), reportTail))
}

// The GPU's driver and vendor:device come from sysfs's DRM class; a card it does not tell of
// adds nothing. A tree of the test's own stands for sysfs, so the test does not hang on the
// machine having a GPU.
func TestGPUVersions(t *testing.T) {
	t.Parallel()

	drm := t.TempDir()
	device := filepath.Join(drm, "card1", "device")
	require.NoError(t, os.MkdirAll(filepath.Join(drm, "drivers", "amdgpu"), 0o755))
	require.NoError(t, os.MkdirAll(device, 0o755))
	require.NoError(t, os.Symlink(filepath.Join(drm, "drivers", "amdgpu"), filepath.Join(device, "driver")))
	require.NoError(t, os.WriteFile(filepath.Join(device, "vendor"), []byte("0x1002\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(device, "device"), []byte("0x73bf\n"), 0o600))

	v := map[string]string{}
	gpuVersions(v, drm, "/dev/dri/card1")
	assert.Equal(t, map[string]string{"gpu_driver": "amdgpu", "gpu": "0x1002:0x73bf"}, v)

	none := map[string]string{}
	gpuVersions(none, drm, "/dev/dri/card7")
	assert.Empty(t, none)
}
