package app

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/adapters/rtp"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/domain/sessions"
	"github.com/FurmanovVitaliy/pixel-cloud/station-node/internal/drivers/input/gamepad"
)

// portPool hands out the ports of a session's stream.
type portPool interface {
	Take(ctx context.Context) (*rtp.Group, error)
	Give(ctx context.Context, group *rtp.Group) error
}

// padPool makes the players' virtual pads.
type padPool interface {
	Take(ctx context.Context, user, vendor, product string) (*gamepad.Pad, error)
	Give(pad *gamepad.Pad) error
}

// held is what a user holds: the ports, then the pad.
type held struct {
	ports *rtp.Group
	pad   *gamepad.Pad
}

// resources give each session's player the ports of its stream and a virtual pad; what a user
// holds is given back at once, and what a stopping station still holds by Close.
type resources struct {
	ports portPool
	pads  padPool

	mu   sync.Mutex
	held map[string][]held
}

func newResources(ports portPool, pads padPool) *resources {
	return &resources{ports: ports, pads: pads, held: map[string][]held{}}
}

// Take takes ports and then a pad for the user; when the pad fails, the ports go back.
func (r *resources) Take(ctx context.Context, user, padVendor, padProduct string) (sessions.Held, error) {
	if user == "" {
		return sessions.Held{}, errors.New("resources of no user")
	}

	ports, err := r.ports.Take(ctx)
	if err != nil {
		return sessions.Held{}, fmt.Errorf("ports: %w", err)
	}

	pad, err := r.pads.Take(ctx, user, padVendor, padProduct)
	if err != nil {
		return sessions.Held{}, errors.Join(fmt.Errorf("pad: %w", err), r.ports.Give(context.WithoutCancel(ctx), ports))
	}

	r.mu.Lock()
	r.held[user] = append(r.held[user], held{ports: ports, pad: pad})
	r.mu.Unlock()

	return sessions.Held{Media: ports, Pad: pad}, nil
}

// Give gives back everything the user holds.
func (r *resources) Give(ctx context.Context, user string) error {
	r.mu.Lock()
	list := r.held[user]
	delete(r.held, user)
	r.mu.Unlock()

	return r.give(ctx, list)
}

// Close gives back what the sessions still hold: those that could not stop.
func (r *resources) Close(ctx context.Context) error {
	r.mu.Lock()

	var list []held
	for _, l := range r.held {
		list = append(list, l...)
	}

	r.held = map[string][]held{}
	r.mu.Unlock()

	return r.give(ctx, list)
}

func (r *resources) give(ctx context.Context, list []held) error {
	var errs []error

	for _, h := range list {
		if err := r.pads.Give(h.pad); err != nil {
			errs = append(errs, fmt.Errorf("pad: %w", err))
		}

		if err := r.ports.Give(ctx, h.ports); err != nil {
			errs = append(errs, fmt.Errorf("ports: %w", err))
		}
	}

	return errors.Join(errs...)
}
