package app

import (
	"strings"
	"testing"
)

func TestThreeQuarters(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"MemTotal:       32768000 kB\nMemFree: 1 kB\n": "24000m",
		"MemFree: 1 kB\n":  "",
		"MemTotal: x kB\n": "",
	}
	for in, want := range cases {
		if got := threeQuarters(strings.NewReader(in)); got != want {
			t.Errorf("threeQuarters(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSessionMemoryKeepsTheConfigured(t *testing.T) {
	t.Parallel()

	if got := sessionMemory("8g"); got != "8g" {
		t.Errorf("sessionMemory(8g) = %q", got)
	}

	if got := sessionMemory(""); got == "" {
		t.Error("sessionMemory() is empty on a station with /proc/meminfo")
	}
}
