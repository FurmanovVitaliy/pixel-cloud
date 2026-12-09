package mode

import (
	"sync"
	"testing"
)

func TestSwitch_DefaultsToCircle(t *testing.T) {
	t.Parallel()

	s := NewSwitch()
	if got := s.Get(); got != Circle {
		t.Fatalf("a station that has not registered yet is in the circle mode, got %q", got)
	}
}

func TestSwitch_SetReportsTheChange(t *testing.T) {
	t.Parallel()

	s := NewSwitch()
	if !s.Set(Steam) {
		t.Fatal("circle to steam is a change")
	}

	if got := s.Get(); got != Steam {
		t.Fatalf("got %q, want steam", got)
	}

	if s.Set(Steam) {
		t.Fatal("the same mode again is not a change")
	}

	if !s.Set(Circle) {
		t.Fatal("steam to circle is a change")
	}
}

func TestSwitch_IsShared(t *testing.T) {
	t.Parallel()

	s := NewSwitch()

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			s.Set(Steam)
			s.Set(Circle)
			_ = s.Get()
		})
	}

	wg.Wait()
}
