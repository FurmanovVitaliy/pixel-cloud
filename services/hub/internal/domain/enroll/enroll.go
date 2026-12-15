// Package enroll keeps the stations that come from the account pages: a player takes
// a one-time install code, the station spends it and waits until the owner accepts it.
package enroll

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/go-redis/redis/v8"
)

// CodeTTL is how long an install code holds.
const CodeTTL = 24 * time.Hour

// States of an enrolled station.
const (
	StatePending  = "pending"
	StateAccepted = "accepted"
	StateBanned   = "banned"
)

// Errors returned by the enrollment.
var (
	ErrBadCode       = apperror.New("enroll", "EN-000", "the install code is unknown, spent or expired")
	ErrNameTaken     = apperror.New("enroll", "EN-001", "a station with this name or key already came")
	ErrUnknown       = apperror.New("enroll", "EN-002", "no such station")
	ErrNotPending    = apperror.New("enroll", "EN-003", "the station is not waiting")
	ErrStorageFailed = apperror.New("enroll", "EN-004", "the enrollment storage failed")
	ErrNotAccepted   = apperror.New("enroll", "EN-005", "the station is not accepted")
	ErrNotBanned     = apperror.New("enroll", "EN-006", "the station is not banned")
)

// Tunnel is what an accepted station needs to reach the hub.
type Tunnel struct {
	Address   string `json:"address"`
	Endpoint  string `json:"endpoint"`
	ServerKey string `json:"server_key"`
	HubTarget string `json:"hub_target"`
	HubCA     string `json:"hub_ca"`
	Image     string `json:"image"`
}

// Station is a station that spent an install code.
type Station struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	UserID       int64  `json:"user_id"`
	Username     string `json:"username"`
	WireGuardKey string `json:"wireguard_key"`
	// IdentityKey and DTLSFingerprint are what the owner certifies on accept.
	IdentityKey     string    `json:"identity_key,omitempty"`
	DTLSFingerprint string    `json:"dtls_fingerprint,omitempty"`
	IP              string    `json:"ip"`
	EnrolledAt      time.Time `json:"enrolled_at"`
	State           string    `json:"state"`
	Tunnel          *Tunnel   `json:"tunnel,omitempty"`
	// StationCert is the owner-signed trust.StationCert of an accepted station, for the players'
	// browsers.
	StationCert []byte `json:"station_cert,omitempty"`
}

// Keys are the public keys a station enrolls with.
type Keys struct {
	WireGuard, Identity, DTLSFingerprint string
}

type code struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
}

const (
	stationsKey = "enroll:stations"
	stationKey  = "enroll:station:"
	tokenKey    = "enroll:token:"
	codeKey     = "enroll:code:"
)

// Service keeps the install codes and the enrolled stations in Redis.
type Service struct {
	client redisClient.RedisClient
	now    func() time.Time
}

// New creates the enrollment over the Redis client.
func New(client redisClient.RedisClient) *Service {
	return &Service{client: client, now: time.Now}
}

// hash keeps codes and tokens out of the keys as they are: a leaked key list lets nobody in.
func hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// CreateCode gives the player a one-time install code.
func (s *Service) CreateCode(ctx context.Context, userID int64, username string) (string, time.Time, error) {
	raw := make([]byte, 10)
	if _, err := rand.Read(raw); err != nil { //coverage:ignore crypto/rand does not fail on Linux
		return "", time.Time{}, err
	}

	text := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
	value, _ := json.Marshal(code{UserID: userID, Username: username})

	if err := s.client.Set(ctx, codeKey+hash(text), value, CodeTTL); err != nil {
		return "", time.Time{}, apperror.Wrap(err, ErrStorageFailed)
	}

	return text, s.now().Add(CodeTTL), nil
}

// Enroll spends the code and writes the station down as waiting for the owner.
func (s *Service) Enroll(ctx context.Context, installCode, name string, keys Keys, token, ip string) error {
	var get *redis.StringCmd

	// GET and DEL in one transaction: a code is spent once, however many stations race for it.
	if _, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		get = pipe.Get(ctx, codeKey+hash(installCode))
		pipe.Del(ctx, codeKey+hash(installCode))

		return nil
	}); err != nil && !errors.Is(err, redis.Nil) {
		return apperror.Wrap(err, ErrStorageFailed)
	}

	raw, err := get.Result()
	if errors.Is(err, redis.Nil) {
		return ErrBadCode
	}

	if err != nil { //coverage:ignore GET answers nil or a value once the transaction ran
		return apperror.Wrap(err, ErrStorageFailed)
	}

	var c code
	if jsonErr := json.Unmarshal([]byte(raw), &c); jsonErr != nil {
		return apperror.Wrap(jsonErr, ErrStorageFailed)
	}

	all, err := s.List(ctx)
	if err != nil { //coverage:ignore Redis failing between two calls of one operation
		return err
	}

	if slices.ContainsFunc(all, func(st Station) bool {
		return st.WireGuardKey == keys.WireGuard || st.IdentityKey == keys.Identity ||
			(st.Name == name && st.State != StateBanned)
	}) {
		return ErrNameTaken
	}

	id := hash(token)[:16]
	st := Station{
		ID: id, Name: name, UserID: c.UserID, Username: c.Username, WireGuardKey: keys.WireGuard,
		IdentityKey: keys.Identity, DTLSFingerprint: keys.DTLSFingerprint,
		IP: ip, EnrolledAt: s.now().UTC(), State: StatePending,
	}

	value, _ := json.Marshal(st)

	if _, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, stationKey+id, value, 0)
		pipe.Set(ctx, tokenKey+hash(token), id, 0)
		pipe.SAdd(ctx, stationsKey, id)

		return nil
	}); err != nil { //coverage:ignore Redis failing between two calls of one operation
		return apperror.Wrap(err, ErrStorageFailed)
	}

	return nil
}

// Status is the station's state as its token shows it.
func (s *Service) Status(ctx context.Context, token string) (Station, error) {
	id, err := s.client.Get(ctx, tokenKey+hash(token))
	if errors.Is(err, redis.Nil) {
		return Station{}, ErrUnknown
	}

	if err != nil {
		return Station{}, apperror.Wrap(err, ErrStorageFailed)
	}

	return s.get(ctx, id)
}

func (s *Service) get(ctx context.Context, id string) (Station, error) {
	raw, err := s.client.Get(ctx, stationKey+id)
	if errors.Is(err, redis.Nil) {
		return Station{}, ErrUnknown
	}

	if err != nil {
		return Station{}, apperror.Wrap(err, ErrStorageFailed)
	}

	var st Station
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return Station{}, apperror.Wrap(err, ErrStorageFailed)
	}

	return st, nil
}

func (s *Service) put(ctx context.Context, st Station) error {
	value, _ := json.Marshal(st)
	if err := s.client.Set(ctx, stationKey+st.ID, value, 0); err != nil {
		return apperror.Wrap(err, ErrStorageFailed)
	}

	return nil
}

// List is every enrolled station, the oldest first.
func (s *Service) List(ctx context.Context) ([]Station, error) {
	ids, err := s.client.SMembers(ctx, stationsKey)
	if err != nil {
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	out := make([]Station, 0, len(ids))

	for _, id := range ids {
		st, err := s.get(ctx, id)
		if errors.Is(err, ErrUnknown) {
			continue
		}

		if err != nil {
			return nil, err
		}

		out = append(out, st)
	}

	slices.SortFunc(out, func(a, b Station) int { return a.EnrolledAt.Compare(b.EnrolledAt) })

	return out, nil
}

// Accept lets a waiting station in with the tunnel and the certificate the owner gave it.
func (s *Service) Accept(ctx context.Context, id string, tunnel Tunnel, stationCert []byte) error {
	st, err := s.get(ctx, id)
	if err != nil {
		return err
	}

	if st.State != StatePending {
		return fmt.Errorf("%w: it is %s", ErrNotPending, st.State)
	}

	st.State = StateAccepted
	st.Tunnel = &tunnel
	st.StationCert = stationCert

	return s.put(ctx, st)
}

// Certify replaces the certificate of an accepted station; the next session's offer carries it.
func (s *Service) Certify(ctx context.Context, id string, stationCert []byte) error {
	st, err := s.get(ctx, id)
	if err != nil {
		return err
	}

	if st.State != StateAccepted {
		return fmt.Errorf("%w: it is %s", ErrNotAccepted, st.State)
	}

	st.StationCert = stationCert

	return s.put(ctx, st)
}

// CertAt is the StationCert of the accepted station with this tunnel address; nil if there is
// none.
func (s *Service) CertAt(ctx context.Context, address string) ([]byte, error) {
	all, err := s.List(ctx)
	if err != nil {
		return nil, err
	}

	i := slices.IndexFunc(all, func(st Station) bool {
		return st.State == StateAccepted && st.Tunnel != nil && st.Tunnel.Address == address
	})
	if i < 0 {
		return nil, nil
	}

	return all[i].StationCert, nil
}

// OwnerAt is who installed the accepted station with this tunnel address; 0 if there is none.
func (s *Service) OwnerAt(ctx context.Context, address string) (int64, error) {
	all, err := s.List(ctx)
	if err != nil {
		return 0, err
	}

	i := slices.IndexFunc(all, func(st Station) bool {
		return st.State == StateAccepted && st.Tunnel != nil && st.Tunnel.Address == address
	})
	if i < 0 {
		return 0, nil
	}

	return all[i].UserID, nil
}

// BannedAt reports whether a banned station had this tunnel address: the hub refuses it even
// if its peer is still on the VPS.
func (s *Service) BannedAt(ctx context.Context, address string) (bool, error) {
	all, err := s.List(ctx)
	if err != nil {
		return false, err
	}

	return slices.ContainsFunc(all, func(st Station) bool {
		return st.State == StateBanned && st.Tunnel != nil && st.Tunnel.Address == address
	}), nil
}

// Ban bans the station: it is never let in again under this key. Its tunnel stays on record,
// so the hub can find it among the connected stations.
func (s *Service) Ban(ctx context.Context, id string) (Station, error) {
	st, err := s.get(ctx, id)
	if err != nil {
		return Station{}, err
	}

	st.State = StateBanned

	return st, s.put(ctx, st)
}

// Forget removes a banned station's record. Its key and name are free again: the station may
// spend a new install code and wait for the owner once more.
func (s *Service) Forget(ctx context.Context, id string) error {
	st, err := s.get(ctx, id)
	if err != nil {
		return err
	}

	if st.State != StateBanned {
		return ErrNotBanned
	}

	if _, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Del(ctx, stationKey+id)
		pipe.SRem(ctx, stationsKey, id)

		return nil
	}); err != nil { //coverage:ignore Redis failing between two calls of one operation
		return apperror.Wrap(err, ErrStorageFailed)
	}

	return nil
}
