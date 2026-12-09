// Package playerkeys keeps what the hub knows of a player's keys: the player's
// devices, each with a P-256 key pair, and the data key wraps the player's browser gives for the
// next upload of their data. Any of the player's browsers wraps the data key for every device by
// its public key. None of it is secret: a wrap opens only with a device's private key, which the
// hub has only sealed under a key of the player's (a passkey's PRF or the recovery code) or not
// at all (a browser's own key). Every device is signed by the player's identity key: the hub
// keeps its public half from the first device on and checks the signatures, and the player's
// browsers, which pin it, wrap data keys only for signed devices. A revocation hands over to a
// new identity key, as the revoked device knows the old one: the hub keeps the chain of keys, so
// a browser goes from the key it pinned to the current one.
package playerkeys

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	redisClient "github.com/FurmanovVitaliy/pixel-cloud/common/utils/clients/redis"
	"github.com/go-redis/redis/v8"
)

// Kinds of a device.
const (
	// KindPasskey: the private key is sealed under a key from a passkey's PRF.
	KindPasskey = "passkey"
	// KindBrowser: the browser keeps the private key and cannot export it; the hub has none.
	KindBrowser = "browser"
	// KindRecovery: the private key is sealed under a key from the recovery code.
	KindRecovery = "recovery"
	// KindPassword: the private key is sealed under a key from the player's login password, so
	// logging in opens the saves on any device.
	KindPassword = "password"
)

// maxSealedPrivate bounds a sealed private key: a PKCS#8 P-256 key and AES-GCM's overhead.
const maxSealedPrivate = 512

// pendingTTL is how long the wraps of the next upload wait for it: a session with its pauses.
const pendingTTL = 24 * time.Hour

// maxDevices bounds a player's devices.
const maxDevices = 16

// Errors of the player's keys.
var (
	ErrBadDevice     = apperror.New("playerkeys", "PK-000", "the device is not one the hub can keep")
	ErrNoDevice      = apperror.New("playerkeys", "PK-001", "the player has no such device")
	ErrTooManyDevice = apperror.New("playerkeys", "PK-002", "the player has too many devices")
	ErrNoPending     = apperror.New("playerkeys", "PK-003", "the player's browser gave no wraps for this upload")
	ErrStorageFailed = apperror.New("playerkeys", "PK-004", "the player's keys storage failed")
	ErrNotSigned     = apperror.New("playerkeys", "PK-005", "the player's identity key did not sign this")
	ErrLastDevice    = apperror.New("playerkeys", "PK-006", "the player's last device stays")
	ErrNoChallenge   = apperror.New("playerkeys", "PK-008", "no such recovery challenge, or it is used or expired")
)

// Device is one holder of a player's key K_p.
type Device struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"created_at"`
	// CredentialID is the passkey's credential id, base64url, which the browser asks the
	// passkey's PRF by; empty for the other kinds.
	CredentialID string `json:"credential_id,omitempty"`
	// PublicKey is the device's uncompressed P-256 public key: data keys are wrapped by it.
	PublicKey []byte `json:"public_key"`
	// SealedPrivate is the device's private key sealed under the passkey's or the recovery
	// code's key; a browser's own key has none.
	SealedPrivate []byte `json:"sealed_private,omitempty"`
	// Endorsement is the identity key's signature of the device (trust.DeviceMessage).
	Endorsement []byte `json:"endorsement"`
	// WrappedIdentity is the identity key's private half wrapped for the device, so it signs
	// the devices the player adds from it.
	WrappedIdentity []byte `json:"wrapped_identity"`
	// Session is the login session a browser's key was made in, signed with it: the page shows
	// them as one device. The hub takes it from the login, never from the request.
	Session string `json:"session,omitempty"`
}

// sized tells whether the device's fields have sizes the hub keeps.
func (d Device) sized() bool {
	return d.Name != "" && len(d.Name) <= 64 && len(d.CredentialID) <= 1024 && len(d.SealedPrivate) <= maxSealedPrivate &&
		len(d.WrappedIdentity) > 0 && len(d.WrappedIdentity) <= maxSealedPrivate
}

func (d Device) valid() bool {
	if !d.sized() {
		return false
	}

	if _, err := trust.ParseDevicePublicKey(d.PublicKey); err != nil {
		return false
	}

	switch d.Kind {
	case KindPasskey:
		return d.CredentialID != "" && len(d.SealedPrivate) > 0 && d.Session == ""
	case KindRecovery, KindPassword:
		return d.CredentialID == "" && len(d.SealedPrivate) > 0 && d.Session == ""
	case KindBrowser:
		return d.CredentialID == "" && len(d.SealedPrivate) == 0 && d.Session != "" && len(d.Session) <= 64
	}

	return false
}

// Wraps are the data key K_d of one archive, wrapped under each device's K_p, by device id.
type Wraps map[string][]byte

// Pending is what the player's browser gave for the next upload of their data: the archive's
// version, which the station seals into it, and the wraps of its data key.
type Pending struct {
	ArchiveVersion uint64 `json:"archive_version"`
	Wraps          Wraps  `json:"wraps"`
}

const (
	devicesKey  = "playerkeys:devices:"
	pendingKey  = "playerkeys:pending:"
	identityKey = "playerkeys:identity:"
	chainKey    = "playerkeys:identity_chain:"
	recoveryKey = "playerkeys:recovery_challenge:"
)

// Link is one identity key of the player's chain: the first one comes with the first device, each
// later one with a revocation the key before it signed.
type Link struct {
	Identity []byte `json:"identity"`
	// Revoked is the device the revocation took out; Signature is the key before's signature of
	// trust.RevokeMessage(player, Revoked, Identity). Both are empty in the first link.
	Revoked   string `json:"revoked,omitempty"`
	Signature []byte `json:"signature,omitempty"`
}

// Handover is how a revocation hands over to a new identity key.
type Handover struct {
	NewIdentity []byte
	// Signature is the current identity key's signature of trust.RevokeMessage.
	Signature []byte
	// Devices are the devices that stay, by id, signed by the new key with it wrapped for them.
	Devices map[string]Reendorsement
}

// Reendorsement is a staying device's new signature and wrapped identity key.
type Reendorsement struct {
	Endorsement     []byte
	WrappedIdentity []byte
}

// Service keeps the players' devices and pending wraps in Redis. The changes of one player's
// devices go one at a time: the hub is one process.
type Service struct {
	client redisClient.RedisClient
	now    func() time.Time

	mu    sync.Mutex
	users map[string]*sync.Mutex
}

// New creates the service over the Redis client.
func New(client redisClient.RedisClient) *Service {
	return &Service{client: client, now: time.Now, users: map[string]*sync.Mutex{}}
}

func (s *Service) lock(user string) func() {
	s.mu.Lock()

	m, ok := s.users[user]
	if !ok {
		m = &sync.Mutex{}
		s.users[user] = m
	}
	s.mu.Unlock()
	m.Lock()

	return m.Unlock
}

// Identity is the player's identity public key; nil before the first device.
func (s *Service) Identity(ctx context.Context, user string) ([]byte, error) {
	raw, err := s.client.Get(ctx, identityKey+user)
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}

	if err != nil {
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	return []byte(raw), nil
}

// Devices lists the player's devices, the oldest first.
func (s *Service) Devices(ctx context.Context, user string) ([]Device, error) {
	raw, err := s.client.Get(ctx, devicesKey+user)
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}

	if err != nil {
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	var devices []Device
	if err := json.Unmarshal([]byte(raw), &devices); err != nil {
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	return devices, nil
}

// AddDevice keeps a new device of the player, signed by the player's identity key, and returns
// it with its id. The player's first device brings the identity key (identity); later ones are
// checked against the one kept, and identity is then empty or the same.
func (s *Service) AddDevice(ctx context.Context, user string, d Device, identity []byte) (Device, error) {
	if !d.valid() {
		return Device{}, ErrBadDevice
	}

	defer s.lock(user)()

	devices, err := s.Devices(ctx, user)
	if err != nil {
		return Device{}, err
	}

	kept, err := s.identityFor(ctx, user, identity, len(devices))
	if err != nil {
		return Device{}, err
	}

	key, err := trust.ParseIdentityKey(kept)
	if err != nil {
		return Device{}, ErrBadDevice
	}

	if !trust.VerifyIdentitySignature(key, trust.DeviceMessage(user, d.Kind, d.Name, d.Session, d.PublicKey, d.CredentialID), d.Endorsement) {
		return Device{}, ErrNotSigned
	}

	if len(devices) >= maxDevices {
		return Device{}, ErrTooManyDevice
	}

	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil { //coverage:ignore crypto/rand does not fail
		return Device{}, err
	}

	d.ID, d.CreatedAt = hex.EncodeToString(raw), s.now().UTC()

	if len(devices) > 0 {
		return d, s.putDevices(ctx, user, append(devices, d))
	}

	// The first device and the identity key it brings go together.
	value, _ := json.Marshal([]Device{d})
	chain, _ := json.Marshal([]Link{{Identity: kept}})

	if _, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, identityKey+user, kept, 0)
		pipe.Set(ctx, chainKey+user, chain, 0)
		pipe.Set(ctx, devicesKey+user, value, 0)

		return nil
	}); err != nil {
		return Device{}, apperror.Wrap(err, ErrStorageFailed)
	}

	return d, nil
}

// Chain is the player's identity keys, the first one first.
func (s *Service) Chain(ctx context.Context, user string) ([]Link, error) {
	raw, err := s.client.Get(ctx, chainKey+user)
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}

	if err != nil {
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	var chain []Link
	if err := json.Unmarshal([]byte(raw), &chain); err != nil {
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	return chain, nil
}

// identityFor is the identity key a new device is checked against: the one kept, or for the
// first device the one it brings; another one than kept is refused, and so are devices without
// a key kept.
func (s *Service) identityFor(ctx context.Context, user string, given []byte, devices int) ([]byte, error) {
	kept, err := s.Identity(ctx, user)
	if err != nil {
		return nil, err
	}

	switch {
	case kept == nil && devices > 0:
		return nil, ErrNotSigned
	case kept == nil:
		return given, nil
	case given != nil && !bytes.Equal(kept, given):
		return nil, ErrNotSigned
	}

	return kept, nil
}

// RemoveDevice forgets the player's device and hands over to a new identity key: the current key
// signs the revocation with the new key, and every staying device comes signed by the new key and
// with it wrapped. All of it is kept in one step; the last device stays. ErrNoDevice when there
// is no such device.
func (s *Service) RemoveDevice(ctx context.Context, user, id string, h Handover) error {
	defer s.lock(user)()

	devices, err := s.verifyHandover(ctx, user, id, h)
	if err != nil {
		return err
	}

	chain, err := s.Chain(ctx, user)
	if err != nil {
		return err
	}

	chain = append(chain, Link{Identity: h.NewIdentity, Revoked: id, Signature: h.Signature})
	devicesValue, _ := json.Marshal(devices)
	chainValue, _ := json.Marshal(chain)

	if _, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		pipe.Set(ctx, devicesKey+user, devicesValue, 0)
		pipe.Set(ctx, identityKey+user, h.NewIdentity, 0)
		pipe.Set(ctx, chainKey+user, chainValue, 0)

		return nil
	}); err != nil {
		return apperror.Wrap(err, ErrStorageFailed)
	}

	return nil
}

// verifyHandover checks a revocation and gives the devices that stay, signed by the new key.
func (s *Service) verifyHandover(ctx context.Context, user, id string, h Handover) ([]Device, error) {
	kept, err := s.Identity(ctx, user)
	if err != nil {
		return nil, err
	}

	current, err := trust.ParseIdentityKey(kept)
	if err != nil || !trust.VerifyIdentitySignature(current, trust.RevokeMessage(user, id, h.NewIdentity), h.Signature) {
		return nil, ErrNotSigned
	}

	next, err := trust.ParseIdentityKey(h.NewIdentity)
	if err != nil || bytes.Equal(h.NewIdentity, kept) {
		return nil, ErrNotSigned
	}

	devices, err := s.Devices(ctx, user)
	if err != nil {
		return nil, err
	}

	i := slices.IndexFunc(devices, func(d Device) bool { return d.ID == id })
	if i < 0 {
		return nil, ErrNoDevice
	}

	if len(devices) == 1 {
		return nil, ErrLastDevice
	}

	return reendorse(user, slices.Delete(devices, i, i+1), next, h.Devices)
}

// reendorse gives every staying device the new key's signature and wrapped identity; one missing
// or not signed by the new key refuses the revocation.
func reendorse(user string, staying []Device, next *ecdsa.PublicKey, given map[string]Reendorsement) ([]Device, error) {
	if len(given) != len(staying) {
		return nil, ErrNotSigned
	}

	for j := range staying {
		d := &staying[j]

		re, ok := given[d.ID]
		if !ok || len(re.WrappedIdentity) == 0 || len(re.WrappedIdentity) > maxSealedPrivate ||
			!trust.VerifyIdentitySignature(next, trust.DeviceMessage(user, d.Kind, d.Name, d.Session, d.PublicKey, d.CredentialID), re.Endorsement) {
			return nil, ErrNotSigned
		}

		d.Endorsement, d.WrappedIdentity = re.Endorsement, re.WrappedIdentity
	}

	return staying, nil
}

// Discard forgets a device the hub has just kept and could not give the player's data: it opens
// nothing yet, so no signature is asked.
func (s *Service) Discard(ctx context.Context, user, id string) error {
	defer s.lock(user)()

	return s.removeDevice(ctx, user, id)
}

func (s *Service) removeDevice(ctx context.Context, user, id string) error {
	devices, err := s.Devices(ctx, user)
	if err != nil {
		return err
	}

	i := slices.IndexFunc(devices, func(d Device) bool { return d.ID == id })
	if i < 0 {
		return ErrNoDevice
	}

	if len(devices) == 1 {
		return ErrLastDevice
	}

	return s.putDevices(ctx, user, slices.Delete(devices, i, i+1))
}

func (s *Service) putDevices(ctx context.Context, user string, devices []Device) error {
	value, _ := json.Marshal(devices)
	if err := s.client.Set(ctx, devicesKey+user, value, 0); err != nil {
		return apperror.Wrap(err, ErrStorageFailed)
	}

	return nil
}

// SetPending keeps the wraps the player's browser gives for the next upload, of the player's
// known devices only. It holds the player's lock: AddPendingWrap must not put back an older
// session's wraps over it.
func (s *Service) SetPending(ctx context.Context, user string, p Pending) error {
	defer s.lock(user)()

	devices, err := s.Devices(ctx, user)
	if err != nil {
		return err
	}

	if p.ArchiveVersion == 0 || len(p.Wraps) == 0 {
		return ErrBadDevice
	}

	for id := range p.Wraps {
		if !slices.ContainsFunc(devices, func(d Device) bool { return d.ID == id }) {
			return ErrNoDevice
		}
	}

	value, _ := json.Marshal(p)
	if err := s.client.Set(ctx, pendingKey+user, value, pendingTTL); err != nil {
		return apperror.Wrap(err, ErrStorageFailed)
	}

	return nil
}

// CurrentPending gives the wraps of the next upload as the hub keeps them; nil when none waits.
func (s *Service) CurrentPending(ctx context.Context, user string) (*Pending, error) {
	raw, err := s.client.Get(ctx, pendingKey+user)
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}

	if err != nil {
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	var p Pending
	if jsonErr := json.Unmarshal([]byte(raw), &p); jsonErr != nil {
		return nil, apperror.Wrap(jsonErr, ErrStorageFailed)
	}

	return &p, nil
}

// AddPendingWrap gives a new device the next upload's data key, so a device added while a session
// runs opens what that session uploads. A wrap of a version the hub no longer waits for
// is left out: the session it was for has a newer one.
func (s *Service) AddPendingWrap(ctx context.Context, user string, version uint64, device string, wrap []byte) error {
	defer s.lock(user)()

	p, err := s.CurrentPending(ctx, user)
	if err != nil || p == nil || p.ArchiveVersion != version {
		return err
	}

	if p.Wraps == nil {
		p.Wraps = Wraps{}
	}

	p.Wraps[device] = wrap

	value, _ := json.Marshal(p)
	if err := s.client.Set(ctx, pendingKey+user, value, pendingTTL); err != nil {
		return apperror.Wrap(err, ErrStorageFailed)
	}

	return nil
}

// Pending gives the wraps the player's browser gave for an upload of the archive version, for the
// player's devices of now only: a device revoked since keeps none; ErrNoPending when there are
// none for it.
func (s *Service) Pending(ctx context.Context, user string, version uint64) (Wraps, error) {
	raw, err := s.client.Get(ctx, pendingKey+user)
	if errors.Is(err, redis.Nil) {
		return nil, ErrNoPending
	}

	if err != nil {
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	var p Pending
	if jsonErr := json.Unmarshal([]byte(raw), &p); jsonErr != nil {
		return nil, apperror.Wrap(jsonErr, ErrStorageFailed)
	}

	if p.ArchiveVersion != version {
		return nil, ErrNoPending
	}

	devices, err := s.Devices(ctx, user)
	if err != nil {
		return nil, err
	}

	for id := range p.Wraps {
		if !slices.ContainsFunc(devices, func(d Device) bool { return d.ID == id }) {
			delete(p.Wraps, id)
		}
	}

	if len(p.Wraps) == 0 {
		return nil, ErrNoPending
	}

	return p.Wraps, nil
}

// challengeTTL is how long a recovery challenge waits for the player to pick their file.
const challengeTTL = 10 * time.Minute

// RecoveryChallengeSize is the size of a recovery challenge.
const RecoveryChallengeSize = 32

// NewRecoveryChallenge makes the player's one-time recovery challenge: the identity key
// signs it to reset the password. A new one replaces the one before.
func (s *Service) NewRecoveryChallenge(ctx context.Context, user string) ([]byte, error) {
	challenge := make([]byte, RecoveryChallengeSize)
	if _, err := rand.Read(challenge); err != nil { //coverage:ignore crypto/rand does not fail
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	if err := s.client.Set(ctx, recoveryKey+user, hex.EncodeToString(challenge), challengeTTL); err != nil {
		return nil, apperror.Wrap(err, ErrStorageFailed)
	}

	return challenge, nil
}

// TakeRecoveryChallenge uses up the player's recovery challenge: ErrNoChallenge unless it is the
// one kept. A wrong guess uses it up too, so each challenge takes one try.
func (s *Service) TakeRecoveryChallenge(ctx context.Context, user string, challenge []byte) error {
	var kept *redis.StringCmd

	if _, err := s.client.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		kept = pipe.Get(ctx, recoveryKey+user)
		pipe.Del(ctx, recoveryKey+user)

		return nil
	}); err != nil && !errors.Is(err, redis.Nil) {
		return apperror.Wrap(err, ErrStorageFailed)
	}

	raw, err := hex.DecodeString(kept.Val())
	if err != nil || len(raw) != RecoveryChallengeSize || subtle.ConstantTimeCompare(raw, challenge) != 1 {
		return ErrNoChallenge
	}

	return nil
}
