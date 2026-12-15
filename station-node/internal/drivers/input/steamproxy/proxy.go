package steamproxy

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

//go:embed uinput-proxy
var proxyELF []byte

// The proxy is extracted once. A running copy keeps its inode across the rename.
var extractOnce sync.Mutex

// Start runs the session's uinput proxy and waits until its device is usable by the game.
// stop ends the process. On failure no process is left.
func Start(sessionID string) (node string, stop func(), err error) {
	if !ValidID(sessionID) {
		return "", nil, errors.New("bad session id")
	}

	bin, err := proxyBinary()
	if err != nil {
		return "", nil, err
	}

	// The proxy outlives the call that started it; stop() is what ends it.
	//nolint:gosec // G204: the binary is the station's own proxy and the id was checked above
	cmd := exec.CommandContext(context.Background(), bin, sessionID)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}

	if err := cmd.Start(); err != nil {
		return "", nil, fmt.Errorf("uinput proxy: %w", err)
	}

	proc := &proxyProc{cmd: cmd}
	node = "/dev/" + NodePrefix + sessionID

	if err := waitUsable(node, proc); err != nil {
		proc.stop()

		return "", nil, err
	}

	return node, proc.stop, nil
}

func waitUsable(node string, proc *proxyProc) error {
	deadline := time.Now().Add(2 * time.Second)

	for {
		if nodeUsable(node) {
			return nil
		}

		if !proc.alive() {
			return errors.New("uinput proxy exited")
		}

		if time.Now().After(deadline) {
			return errors.New("session uinput did not become usable")
		}

		time.Sleep(20 * time.Millisecond)
	}
}

// nodeUsable: the game opens the node through its group. gid 0 is not added to the container.
func nodeUsable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}

	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}

	perm := info.Mode().Perm()
	if perm&0o004 != 0 {
		return true
	}

	return st.Gid != 0 && perm&0o040 != 0
}

func proxyBinary() (string, error) {
	extractOnce.Lock()
	defer extractOnce.Unlock()

	path := filepath.Join(RuntimeDir, "uinput-proxy")

	//nolint:gosec // G304: the path is the station's runtime directory, not user input
	current, err := os.ReadFile(path)
	if err == nil && bytes.Equal(current, proxyELF) {
		return path, nil
	}

	if err := os.MkdirAll(RuntimeDir, 0o700); err != nil {
		return "", err
	}

	tmp := path + ".new"
	//nolint:gosec // G302,G306: the station user executes this proxy; the runtime directory is not world-accessible
	if err := os.WriteFile(tmp, proxyELF, 0o755); err != nil {
		return "", err
	}

	if err := os.Rename(tmp, path); err != nil {
		return "", err
	}

	return path, nil
}

type proxyProc struct {
	cmd  *exec.Cmd
	once sync.Once
}

func (p *proxyProc) alive() bool {
	if p.cmd.Process == nil {
		return false
	}

	return p.cmd.Process.Signal(syscall.Signal(0)) == nil
}

func (p *proxyProc) stop() {
	p.once.Do(func() {
		if p.cmd.Process == nil {
			return
		}

		_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGTERM)

		done := make(chan struct{})

		go func() {
			_ = p.cmd.Wait()

			close(done)
		}()

		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()

		select {
		case <-done:
		case <-timer.C:
			_ = syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL)

			<-done
		}
	})
}
