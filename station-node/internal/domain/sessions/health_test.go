package sessions_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
)

// fakeSteamInput is a steam input driver that is ready or not.
type fakeSteamInput struct{ notReady error }

func (f fakeSteamInput) Ready() error       { return f.notReady }
func (fakeSteamInput) DirReady() error      { return nil }
func (fakeSteamInput) ValidID(string) bool  { return true }
func (fakeSteamInput) Dir(id string) string { return "/dev/pixel-cloud-steam/" + id }
func (fakeSteamInput) Start(string) (string, func(), error) {
	return "", nil, errors.New("not in a test")
}

// Health names, for the owner's panel, each driver that is not ready, and Steam Input when it is
// off; a station without game slots has nothing of it to tell.
func TestHealth_NamesTheDriversThatAreNotReady(t *testing.T) {
	t.Parallel()

	svc, _ := newService(t, 1, newFakeResources(t), newFakeRunner())
	svc.WithDrivers(fakeSteamInput{notReady: errors.New("udev seat rule is missing")},
		sessions.Probe{Name: "sandbox docker", Check: func() error { return errors.New("the daemon does not answer") }},
		sessions.Probe{Name: "media vaapi", Check: func() error { return nil }},
	)

	problems := svc.Health().Problems
	assert.Contains(t, problems, "sandbox docker: the daemon does not answer")
	assert.Contains(t, problems, "Steam Input is off: udev seat rule is missing")
	assert.NotContains(t, problems, "media vaapi")

	svc.WithDrivers(nil)
	assert.Contains(t, svc.Health().Problems, "Steam Input is off: the station runs no steam input driver")

	svc.SetJournalReadable(false)
	assert.Contains(t, svc.Health().Problems,
		"the reports of failed sessions go without the kernel's lines: the station cannot read the journal")

	idle, _ := newService(t, 0, newFakeResources(t), newFakeRunner())
	idle.WithDrivers(nil, sessions.Probe{Name: "sandbox docker", Check: func() error { return errors.New("down") }})
	assert.Empty(t, idle.Health().Problems)
}
