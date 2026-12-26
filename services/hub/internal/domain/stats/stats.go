// Package stats keeps what players played and hosted, for their account page.
package stats

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/go-redis/redis/v8"
)

const (
	userKey   = "stats:user:"
	gamesKey  = "stats:games:"
	lastKey   = "stats:last:"
	guestsKey = "stats:guests:"
)

// Session is a closed play session with the time a player was connected to it.
type Session struct {
	PlayerID int64
	// HostID is who installed the station; 0 when nobody is on record.
	HostID  int64
	GameID  string
	Played  time.Duration
	EndedAt time.Time
}

// Last is the player's most recent session.
type Last struct {
	GameID  string    `json:"game_id"`
	Played  int64     `json:"played_ms"`
	EndedAt time.Time `json:"ended_at"`
}

// Badge is a threshold a player has reached.
type Badge struct {
	ID string
	// Progress and Goal are in the badge's own unit: hours, players or sessions.
	Progress, Goal int64
	Earned         bool
	// Reward is the pixels the badge adds to the player's once earned.
	Reward int64
}

// Summary is what the account page shows.
type Summary struct {
	Played, Hosted time.Duration
	Sessions       int64
	// FavoriteGame is the game with the most time; empty with no sessions.
	FavoriteGame string
	Last         *Last
	Guests       int64
	Points       int64
	Badges       []Badge
	// GamePlayed holds per-game playtime on PixelCloud; nil when no game time is recorded.
	GamePlayed map[string]time.Duration
}

// Service keeps the stats in Redis.
type Service struct {
	client redisClient.RedisClient
}

// New creates the stats over the Redis client.
func New(client redisClient.RedisClient) *Service {
	return &Service{client: client}
}

// Record adds a closed session to its player's and its host's stats. A session nobody was
// connected to is not counted.
func (s *Service) Record(ctx context.Context, session Session) error {
	if session.Played <= 0 {
		return nil
	}

	ms := session.Played.Milliseconds()
	player := strconv.FormatInt(session.PlayerID, 10)
	last, _ := json.Marshal(Last{GameID: session.GameID, Played: ms, EndedAt: session.EndedAt})

	_, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.HIncrBy(ctx, userKey+player, "played_ms", ms)
		pipe.HIncrBy(ctx, userKey+player, "sessions", 1)
		pipe.HIncrBy(ctx, gamesKey+player, session.GameID, ms)
		pipe.Set(ctx, lastKey+player, last, 0)

		if session.HostID != 0 {
			host := strconv.FormatInt(session.HostID, 10)
			pipe.HIncrBy(ctx, userKey+host, "hosted_ms", ms)

			if session.HostID != session.PlayerID {
				pipe.SAdd(ctx, guestsKey+host, player)
			}
		}

		return nil
	})

	return err
}

// gamesPlayed is the time played per game, nil when none has any, and the game played the longest;
// of games played as long, the first by name.
func gamesPlayed(games map[string]string) (map[string]time.Duration, string) {
	var (
		played   map[string]time.Duration
		most     int64
		favorite string
	)

	for game, ms := range games {
		n := number(ms)
		if n > 0 {
			if played == nil {
				played = make(map[string]time.Duration, len(games))
			}

			played[game] = time.Duration(n) * time.Millisecond
		}

		if n > most || (n == most && game < favorite) {
			most, favorite = n, game
		}
	}

	return played, favorite
}

// Get is the player's summary; a player without sessions gets zeros.
func (s *Service) Get(ctx context.Context, userID int64) (Summary, error) {
	id := strconv.FormatInt(userID, 10)

	user, err := s.client.HGetAll(ctx, userKey+id)
	if err != nil {
		return Summary{}, err
	}

	games, err := s.client.HGetAll(ctx, gamesKey+id)
	if err != nil { //coverage:ignore Redis failing between two calls of one read
		return Summary{}, err
	}

	guests, err := s.client.SCard(ctx, guestsKey+id)
	if err != nil { //coverage:ignore Redis failing between two calls of one read
		return Summary{}, err
	}

	sum := Summary{
		Played:   time.Duration(number(user["played_ms"])) * time.Millisecond,
		Hosted:   time.Duration(number(user["hosted_ms"])) * time.Millisecond,
		Sessions: number(user["sessions"]),
		Guests:   guests,
	}

	sum.GamePlayed, sum.FavoriteGame = gamesPlayed(games)

	raw, err := s.client.Get(ctx, lastKey+id)
	if err != nil && !errors.Is(err, redis.Nil) { //coverage:ignore Redis failing between two calls of one read
		return Summary{}, err
	}

	if raw != "" {
		var last Last
		if json.Unmarshal([]byte(raw), &last) == nil {
			sum.Last = &last
		}
	}

	sum.Badges = Badges(sum)
	sum.Points = Total(sum)

	return sum, nil
}

// Points are a point per hour played and two per hour hosted; earned badges add their
// rewards on top.
func Points(played, hosted time.Duration) int64 {
	return int64((played.Hours() + 2*hosted.Hours()))
}

// Total is the player's pixels: the hours' and the earned badges' rewards.
func Total(sum Summary) int64 {
	total := Points(sum.Played, sum.Hosted)

	for _, b := range sum.Badges {
		if b.Earned {
			total += b.Reward
		}
	}

	return total
}

// badgeRule is one badge: its id, goal, reward and the progress it counts.
type badgeRule struct {
	id       string
	goal     int64
	reward   int64
	progress func(Summary) int64
}

func hours(d time.Duration) int64 { return int64(d.Hours()) }

var badgeRules = []badgeRule{
	// The rewards grow with the threshold.
	{"first-session", 1, 10, func(s Summary) int64 { return s.Sessions }},
	{"player-10h", 10, 25, func(s Summary) int64 { return hours(s.Played) }},
	{"player-100h", 100, 100, func(s Summary) int64 { return hours(s.Played) }},
	{"host-10h", 10, 25, func(s Summary) int64 { return hours(s.Hosted) }},
	{"host-100h", 100, 100, func(s Summary) int64 { return hours(s.Hosted) }},
	{"first-guest", 1, 10, func(s Summary) int64 { return s.Guests }},
	{"guests-5", 5, 50, func(s Summary) int64 { return s.Guests }},
}

// Badges are all the badges with the player's progress towards each.
func Badges(sum Summary) []Badge {
	badges := make([]Badge, 0, len(badgeRules))

	for _, rule := range badgeRules {
		progress := min(rule.progress(sum), rule.goal)
		badges = append(badges, Badge{ID: rule.id, Progress: progress, Goal: rule.goal, Earned: progress >= rule.goal, Reward: rule.reward})
	}

	return badges
}

func number(text string) int64 {
	n, _ := strconv.ParseInt(text, 10, 64)
	return n
}
