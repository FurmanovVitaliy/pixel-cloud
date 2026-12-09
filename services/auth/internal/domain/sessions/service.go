package sessions

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/pixel-cloud/services/auth/internal/domain/account"
)

// Service opens login sessions, exchanges their refresh tokens, lists and ends them, and tells the
// other features and services who a caller is.
type Service struct {
	log   *slog.Logger
	users Users
	apps  Apps
	// appSecrets sign each app's access tokens; they come from the config, never from the
	// database.
	appSecrets map[int32]string
	// cache keeps each app as read once: the migrations write them and nothing changes them while
	// auth runs, and every player's call names one. Only apps with a secret are looked up, so it
	// holds no more than appSecrets.
	cache      sync.Map
	store      Store
	accessTTL  time.Duration
	refreshTTL time.Duration
	// places names the country of a new session; nil, none.
	places Places
	// avatars adds the avatar of a linked account to the user a check returns; nil, none.
	avatars Avatars
	// confirmedOnly refuses VerifyAccess to an account that has not confirmed its email.
	confirmedOnly bool
}

// New is the service over the stores; the secrets sign the access tokens of their apps.
func New(log *slog.Logger, users Users, apps Apps, appSecrets map[int32]string, store Store, accessTTL, refreshTTL time.Duration) *Service {
	return &Service{
		log:        log.With(slog.String("component", "sessions")),
		users:      users,
		apps:       apps,
		appSecrets: appSecrets,
		store:      store,
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
	}
}

// WithPlaces makes a new session keep the country of its address.
func (s *Service) WithPlaces(places Places) *Service {
	s.places = places
	return s
}

// WithAvatars adds what Avatars knows to the users the checks return.
func (s *Service) WithAvatars(avatars Avatars) *Service {
	s.avatars = avatars
	return s
}

// ConfirmedOnly makes VerifyAccess refuse an account whose email is not confirmed: on when auth
// sends the codes that confirm one.
func (s *Service) ConfirmedOnly(on bool) *Service {
	s.confirmedOnly = on
	return s
}

// App is the application with the id and its signing secret from the config; an unknown id is
// ErrAppNotFound, and so is an app without a secret: it could only sign tokens with an empty key.
func (s *Service) App(ctx context.Context, appID int32) (account.App, error) {
	secret := s.appSecrets[appID]
	if secret == "" {
		return account.App{}, ErrAppNotFound
	}

	if cached, ok := s.cache.Load(appID); ok {
		app, _ := cached.(account.App)
		return app, nil
	}

	app, err := s.apps.App(ctx, appID)
	if errors.Is(err, account.ErrAppNotFound) {
		return account.App{}, ErrAppNotFound
	}

	if err != nil {
		return account.App{}, err
	}

	app.Secret = secret
	s.cache.Store(appID, app)

	return app, nil
}

// country is the country of an address, "" when unknown or without places. Only the country is
// kept with a session, not the address or its city.
func (s *Service) country(ip string) string {
	if s.places == nil {
		return ""
	}

	_, country := s.places.Place(ip)

	return country
}

// withAvatar is the user with what avatars adds.
func (s *Service) withAvatar(ctx context.Context, user account.User) account.User {
	if s.avatars == nil {
		return user
	}

	return s.avatars.WithAvatar(ctx, user)
}
