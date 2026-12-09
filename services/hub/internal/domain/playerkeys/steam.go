package playerkeys

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/go-redis/redis/v8"
)

// The player's Steam sign-in is apart from their data: the browser gives it only to
// a station the owner trusts. The browser seals it under a key of its own, wrapped for every
// device as the data keys are, and gives it again whenever a trusted station's Steam renews it.

const steamKey = "playerkeys:steam:"

// ErrOlderSignIn means the hub has a Steam sign-in as new as the one given, or newer.
var ErrOlderSignIn = apperror.New("playerkeys", "PK-007", "the hub has a newer Steam sign-in")

// SteamSignIn is the player's Steam sign-in as the browser sealed it.
type SteamSignIn struct {
	Version uint64 `json:"version"`
	Sealed  []byte `json:"sealed"`
	Wraps   Wraps  `json:"wraps"`
}

// SteamSignIn gives the player's Steam sign-in with the wraps of the player's devices of now; nil
// when there is none.
func (s *Service) SteamSignIn(ctx context.Context, user string) (*SteamSignIn, error) {
	in, err := s.steamSignIn(ctx, user)
	if err != nil || in == nil {
		return nil, err
	}

	devices, err := s.Devices(ctx, user)
	if err != nil {
		return nil, err
	}

	for id := range in.Wraps {
		if !slices.ContainsFunc(devices, func(d Device) bool { return d.ID == id }) {
			delete(in.Wraps, id)
		}
	}

	return in, nil
}

// SetSteamSignIn keeps a newer Steam sign-in, wrapped for the player's known devices only.
func (s *Service) SetSteamSignIn(ctx context.Context, user string, in SteamSignIn) error {
	defer s.lock(user)()

	devices, err := s.Devices(ctx, user)
	if err != nil {
		return err
	}

	if in.Version == 0 || len(in.Sealed) == 0 || len(in.Wraps) == 0 {
		return ErrBadDevice
	}

	for id := range in.Wraps {
		if !slices.ContainsFunc(devices, func(d Device) bool { return d.ID == id }) {
			return ErrNoDevice
		}
	}

	have, err := s.steamSignIn(ctx, user)
	if err != nil {
		return err
	}

	if have != nil && in.Version <= have.Version {
		return ErrOlderSignIn
	}

	return s.putSteamSignIn(ctx, user, in)
}

// AddSteamSignInWrap gives a new device the sign-in's key; a wrap of a version the hub no longer
// has is left out: the sign-in it opens is gone.
func (s *Service) AddSteamSignInWrap(ctx context.Context, user string, version uint64, device string, wrap []byte) error {
	defer s.lock(user)()

	have, err := s.steamSignIn(ctx, user)
	if err != nil || have == nil || have.Version != version {
		return err
	}

	if have.Wraps == nil {
		have.Wraps = Wraps{}
	}

	have.Wraps[device] = wrap

	return s.putSteamSignIn(ctx, user, *have)
}

func (s *Service) steamSignIn(ctx context.Context, user string) (*SteamSignIn, error) {
	raw, err := s.client.Get(ctx, steamKey+user)
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}

	if err != nil {
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	var in SteamSignIn
	if jsonErr := json.Unmarshal([]byte(raw), &in); jsonErr != nil {
		return nil, apperror.Wrap(jsonErr, ErrStorageFailed)
	}

	return &in, nil
}

func (s *Service) putSteamSignIn(ctx context.Context, user string, in SteamSignIn) error {
	value, _ := json.Marshal(in)
	if err := s.client.Set(ctx, steamKey+user, value, 0); err != nil {
		return apperror.Wrap(err, ErrStorageFailed)
	}

	return nil
}
