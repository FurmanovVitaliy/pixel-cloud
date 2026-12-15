package showcase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// guestUsername is the station's name of every visitor: a visitor has no account, and the
// station keeps nothing of them.
const guestUsername = "demo_guest"

// maxAddresses bounds the client addresses the play limit remembers; past it the ones with no
// play in the last minute are forgotten.
const maxAddresses = 1024

// Service is the showcase: the station, its games and the one session.
type Service struct {
	log    *slog.Logger
	limits Limits
	cards  []Card
	clock  func() time.Time

	mu      sync.Mutex
	station Station
	games   []Game
	session *session
	plays   map[string][]time.Time
	ended   func(sessionID string)
}

type session struct {
	id        string
	tokenHash [sha256.Size]byte
	created   time.Time
	attached  bool
	// waitUntil is when a session without its visitor ends; zero while the visitor is connected.
	waitUntil time.Time
}

// New is the showcase with its limits and the cards of its games.
func New(log *slog.Logger, limits Limits, cards []Card) *Service {
	return &Service{
		log:    log.With(slog.String("op", "showcase")),
		limits: limits,
		cards:  cards,
		clock:  time.Now,
		plays:  map[string][]time.Time{},
	}
}

// WithClock replaces the clock, for tests.
func (s *Service) WithClock(clock func() time.Time) *Service {
	s.clock = clock
	return s
}

// OnEnded sets what learns of every ended session: the visitor's connection closes.
func (s *Service) OnEnded(fn func(sessionID string)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.ended = fn
}

// SessionDuration is the longest a session lives.
func (s *Service) SessionDuration() time.Duration {
	return s.limits.SessionDuration
}

// StationConnected makes st the showcase's station. A session of a station before it is gone:
// the station that comes back has none.
func (s *Service) StationConnected(st Station) {
	s.mu.Lock()
	s.station, s.games = st, nil
	old := s.take("")
	s.mu.Unlock()

	s.log.Info("the station is connected")
	s.notify(old)
}

// StationGone ends the station's link: its session ends with it. A station replaced by
// another meanwhile is not the showcase's any more and changes nothing.
func (s *Service) StationGone(st Station) {
	s.mu.Lock()
	if s.station != st {
		s.mu.Unlock()
		return
	}

	s.station, s.games = nil, nil
	old := s.take("")
	s.mu.Unlock()

	s.log.Info("the station is gone")
	s.notify(old)
}

// StationGames replaces the station's games with what it reported.
func (s *Service) StationGames(games []Game) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.games = games
}

// SessionEnded is the station's word that a session is over: the game exited or the station
// stopped it.
func (s *Service) SessionEnded(sessionID string) {
	s.mu.Lock()
	old := s.take(sessionID)
	s.mu.Unlock()

	s.notify(old)
}

// Catalog is the station's games with their cards; empty with no station.
func (s *Service) Catalog() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]Entry, 0, len(s.games))
	for i := range s.games {
		out = append(out, Entry{Game: s.games[i], Card: s.card(s.games[i])})
	}

	return out
}

// Bind gives the visitor at address the slot for the game: the station prepares the session,
// and the visitor has the disconnect limit to connect to it.
func (s *Service) Bind(ctx context.Context, address, gameID string, env PlayerEnv) (Bound, error) {
	s.Sweep(ctx)

	token := newToken()

	s.mu.Lock()

	st := s.station
	if st == nil {
		s.mu.Unlock()
		return Bound{}, ErrNoStation
	}

	if s.session != nil {
		s.mu.Unlock()
		return Bound{}, ErrBusy
	}

	game, ok := s.game(gameID)
	if !ok {
		s.mu.Unlock()
		return Bound{}, ErrUnknownGame
	}

	now := s.clock()
	if wait := s.allow(address, now); wait > 0 {
		s.mu.Unlock()
		return Bound{}, &TooManyPlaysError{RetryAfter: wait}
	}

	sess := &session{
		id:        uuid.NewString(),
		tokenHash: sha256.Sum256([]byte(token)),
		created:   now,
		waitUntil: now.Add(s.limits.DisconnectTimeout),
	}
	s.session = sess
	s.mu.Unlock()

	err := st.Command(ctx, Command{
		Kind: CommandCreate, SessionID: sess.id,
		GameID: game.ID, GameName: game.Name, Username: guestUsername, Env: env,
	})
	if err != nil {
		s.log.WarnContext(ctx, "the station refused the session", slog.Any("error", err))
		s.stop(context.WithoutCancel(ctx), sess.id)

		return Bound{}, fmt.Errorf("%w: %w", ErrStation, err)
	}

	s.log.InfoContext(ctx, "a visitor took the showcase", slog.String("session_id", sess.id))

	return Bound{SessionID: sess.id, Token: token, ExpiresAt: now.Add(s.limits.SessionDuration)}, nil
}

// Connect attaches the visitor holding token to the session and starts the game.
func (s *Service) Connect(ctx context.Context, sessionID, token string) error {
	s.mu.Lock()

	sess := s.session
	if !s.holds(sess, sessionID, token) {
		s.mu.Unlock()
		return ErrNotFound
	}

	if s.expired(sess, s.clock()) {
		s.mu.Unlock()
		s.stop(ctx, sessionID)

		return ErrNotFound
	}

	if sess.attached {
		s.mu.Unlock()
		return ErrAttached
	}

	sess.attached, sess.waitUntil = true, time.Time{}
	st := s.station
	s.mu.Unlock()

	if err := st.Command(ctx, Command{Kind: CommandStart, SessionID: sessionID}); err != nil {
		s.log.WarnContext(ctx, "the station did not start the game", slog.Any("error", err))
		s.stop(context.WithoutCancel(ctx), sessionID)

		return fmt.Errorf("%w: %w", ErrStation, err)
	}

	return nil
}

// Disconnect detaches the visitor who left: the station pauses the game, and the session
// waits for them the disconnect limit.
func (s *Service) Disconnect(ctx context.Context, sessionID string) {
	s.mu.Lock()

	sess := s.session
	if sess == nil || sess.id != sessionID || !sess.attached {
		s.mu.Unlock()
		return
	}

	sess.attached, sess.waitUntil = false, s.clock().Add(s.limits.DisconnectTimeout)
	st := s.station
	s.mu.Unlock()

	if err := st.Command(ctx, Command{Kind: CommandPause, SessionID: sessionID}); err != nil {
		s.log.WarnContext(ctx, "the station did not pause the game", slog.Any("error", err))
	}
}

// End ends the session of the visitor holding token at once.
func (s *Service) End(ctx context.Context, sessionID, token string) error {
	s.mu.Lock()
	ok := s.holds(s.session, sessionID, token)
	s.mu.Unlock()

	if !ok {
		return ErrNotFound
	}

	s.stop(ctx, sessionID)

	return nil
}

// Sweep ends the session past its limits.
func (s *Service) Sweep(ctx context.Context) {
	s.mu.Lock()

	sess := s.session
	if sess == nil || !s.expired(sess, s.clock()) {
		s.mu.Unlock()
		return
	}

	s.mu.Unlock()

	s.log.InfoContext(ctx, "the showcase session reached its limit", slog.String("session_id", sess.id))
	s.stop(ctx, sess.id)
}

// Run sweeps every period until ctx is done.
func (s *Service) Run(ctx context.Context, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Sweep(ctx)
		}
	}
}

// stop ends the session: the station stops it and its visitor's connection closes.
func (s *Service) stop(ctx context.Context, sessionID string) {
	s.mu.Lock()
	old := s.take(sessionID)
	st := s.station
	s.mu.Unlock()

	if old == "" { //coverage:ignore another call ended the session between its caller's check and here
		return
	}

	// A session lives only while its station does: st is set.
	if err := st.Command(ctx, Command{Kind: CommandStop, SessionID: old}); err != nil {
		s.log.WarnContext(ctx, "the station did not stop the session", slog.String("session_id", old), slog.Any("error", err))
	}

	s.notify(old)
}

// take drops the session, the one with sessionID or with an empty one whichever there is, and
// returns its id; empty when there was none. The caller holds the lock.
func (s *Service) take(sessionID string) string {
	if s.session == nil || (sessionID != "" && s.session.id != sessionID) {
		return ""
	}

	id := s.session.id
	s.session = nil

	return id
}

func (s *Service) notify(sessionID string) {
	if sessionID == "" {
		return
	}

	s.mu.Lock()
	ended := s.ended
	s.mu.Unlock()

	if ended != nil {
		ended(sessionID)
	}
}

// holds tells whether token is the one of sess with sessionID. The caller holds the lock.
func (s *Service) holds(sess *session, sessionID, token string) bool {
	if sess == nil || sess.id != sessionID || token == "" {
		return false
	}

	sum := sha256.Sum256([]byte(token))

	return subtle.ConstantTimeCompare(sum[:], sess.tokenHash[:]) == 1
}

func (s *Service) expired(sess *session, now time.Time) bool {
	if !now.Before(sess.created.Add(s.limits.SessionDuration)) {
		return true
	}

	return !sess.attached && !now.Before(sess.waitUntil)
}

// game is the station's game with id. The caller holds the lock.
func (s *Service) game(id string) (Game, bool) {
	for i := range s.games {
		if s.games[i].ID == id {
			return s.games[i], true
		}
	}

	return Game{}, false
}

// card is the config's card of game; without one, a card with the station's name of it.
func (s *Service) card(game Game) Card {
	name, folder := strings.ToLower(game.Name), strings.ToLower(game.Folder)

	for i := range s.cards {
		match := strings.ToLower(s.cards[i].Match)
		if match != "" && (strings.Contains(name, match) || strings.Contains(folder, match)) {
			return s.cards[i]
		}
	}

	return Card{Name: game.Name}
}

// allow counts a play from address and returns how long it has to wait instead when it played
// its minute's share already. The caller holds the lock.
func (s *Service) allow(address string, now time.Time) time.Duration {
	if s.limits.PlaysPerMinute <= 0 {
		return 0
	}

	since := now.Add(-time.Minute)

	if len(s.plays) > maxAddresses {
		for addr, times := range s.plays {
			if !times[len(times)-1].After(since) {
				delete(s.plays, addr)
			}
		}
	}

	times := s.plays[address]
	for len(times) > 0 && !times[0].After(since) {
		times = times[1:]
	}

	if len(times) >= s.limits.PlaysPerMinute {
		s.plays[address] = times
		return times[0].Sub(since)
	}

	s.plays[address] = append(times, now)

	return 0
}

func newToken() string {
	var raw [32]byte

	_, _ = rand.Read(raw[:]) // crypto/rand.Read does not fail

	return hex.EncodeToString(raw[:])
}
