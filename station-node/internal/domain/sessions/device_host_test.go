package sessions

import "testing"

func TestDeviceHost(t *testing.T) {
	t.Parallel()

	if got := deviceHost("/dev/input/event3"); got != "/dev/input/event3" {
		t.Fatalf("plain path: %s", got)
	}

	if got := deviceHost("/dev/pcuinput-session-1:/dev/uinput"); got != "/dev/pcuinput-session-1" {
		t.Fatalf("docker form: %s", got)
	}
}
