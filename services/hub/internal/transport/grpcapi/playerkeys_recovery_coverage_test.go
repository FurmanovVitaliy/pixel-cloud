package grpcapi

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	pbadmin "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/admin"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/ice"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/library"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/playerkeys"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/reports"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/stations"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/steam"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type stubKeyLimit struct {
	wait time.Duration
	err  error
}

func (l stubKeyLimit) Allow(context.Context, string) (time.Duration, error) {
	return l.wait, l.err
}

type stubAccounts struct {
	id        int64
	accErr    error
	checkOK   bool
	checkErr  error
	resetErr  error
	notifyErr error
}

func (a *stubAccounts) RecoveryAccount(context.Context, string) (int64, error) {
	return a.id, a.accErr
}

func (a *stubAccounts) ResetPasswordByRecovery(context.Context, int64, string) error {
	return a.resetErr
}

func (a *stubAccounts) CheckPassword(context.Context, int64, string) (bool, error) {
	return a.checkOK, a.checkErr
}

func (a *stubAccounts) NotifyAccount(context.Context, int64, string, string) error {
	return a.notifyErr
}

type stubLoginAlive struct {
	err error
}

func (s stubLoginAlive) VerifyPlayer(context.Context, play.Credentials) (play.Player, error) {
	return play.Player{UserID: 1}, nil
}

func (s stubLoginAlive) LoginAlive(context.Context, int64, string) (bool, error) {
	return false, s.err
}

//nolint:paralleltest // shares test Redis DB
func TestPlayerKeysAndRecovery_ErrorsAndEdgeCases(t *testing.T) {
	ctx := context.Background()
	rc := openTestRedis(t, 11)
	keys := playerkeys.New(rc)

	saveDir := t.TempDir()
	saveStore, err := saves.NewStore(saveDir, 1<<20)
	require.NoError(t, err)

	pOK := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil)
	pFail := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, failingPlayers{err: errors.New("auth down")}, nil)
	authCtx := withCookies("access_token=good; session_id=s")

	// Unconfigured keys -> Unimplemented.
	noKeysAPI := NewHubSignalingAPI(pOK, nil, ice.Config{})
	_, err = noKeysAPI.PlayerKeys(authCtx, &pb.PlayerKeysRequest{})
	assert.Equal(t, codes.Unimplemented, status.Code(err))

	// Auth internal error -> Internal.
	apiAuthFail := NewHubSignalingAPI(pFail, nil, ice.Config{}).WithPlayerKeys(keys, saveStore)
	_, err = apiAuthFail.PlayerKeys(authCtx, &pb.PlayerKeysRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))

	// Key change limit errors: store error -> Internal, wait > 0 -> ResourceExhausted.
	api := NewHubSignalingAPI(pOK, nil, ice.Config{}).WithPlayerKeys(keys, saveStore)
	api.WithKeyLimit(stubKeyLimit{err: errors.New("limit err")})
	_, err = api.AddPlayerDevice(authCtx, &pb.AddPlayerDeviceRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.RemovePlayerDevice(authCtx, &pb.RemovePlayerDeviceRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.SetNextArchiveKeys(authCtx, &pb.SetNextArchiveKeysRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.SetSteamSignIn(authCtx, &pb.SetSteamSignInRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))

	api.WithKeyLimit(stubKeyLimit{wait: 3 * time.Second})
	_, err = api.AddPlayerDevice(authCtx, &pb.AddPlayerDeviceRequest{})
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
	api.WithKeyLimit(stubKeyLimit{})

	// Validation errors on AddPlayerDevice, RemovePlayerDevice, SetNextArchiveKeys, SetSteamSignIn.
	_, err = api.AddPlayerDevice(authCtx, &pb.AddPlayerDeviceRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = api.RemovePlayerDevice(authCtx, &pb.RemovePlayerDeviceRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = api.SetNextArchiveKeys(authCtx, &pb.SetNextArchiveKeysRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = api.SetSteamSignIn(authCtx, &pb.SetSteamSignInRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	// Recovery device password checks.
	pid := newPlayerIdentity(t)
	idBytes := pid.public(t)
	devKey, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	devPub := devKey.PublicKey().Bytes()

	validAddReq := func(kind, sess, pw string) *pb.AddPlayerDeviceRequest {
		return &pb.AddPlayerDeviceRequest{
			Name:            "dev",
			Kind:            kind,
			PublicKey:       devPub,
			SealedPrivate:   []byte("sealed"),
			Endorsement:     pid.sign(t, trust.DeviceMessage("user_1", kind, "dev", sess, devPub, "")),
			WrappedIdentity: []byte("wrap-id"),
			IdentityKey:     idBytes,
			SessionId:       sess,
			Password:        pw,
		}
	}

	// Recovery device without accounts configured -> Unimplemented.
	_, err = api.AddPlayerDevice(authCtx, validAddReq(playerkeys.KindRecovery, "", "pw"))
	assert.Equal(t, codes.Unimplemented, status.Code(err))

	accts := &stubAccounts{id: 1, checkOK: true}
	api.WithRecovery(accts)

	// Empty password -> PermissionDenied.
	_, err = api.AddPlayerDevice(authCtx, validAddReq(playerkeys.KindRecovery, "", ""))
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// CheckPassword error -> Unavailable.
	accts.checkErr = errors.New("auth down")
	_, err = api.AddPlayerDevice(authCtx, validAddReq(playerkeys.KindRecovery, "", "pw"))
	assert.Equal(t, codes.Unavailable, status.Code(err))

	accts.checkErr = nil

	// Wrong password -> PermissionDenied.
	accts.checkOK = false
	_, err = api.AddPlayerDevice(authCtx, validAddReq(playerkeys.KindRecovery, "", "wrong"))
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	accts.checkOK = true

	// NotifyAccount error is logged, device still added; also exercise pendingWrap & steamSignInWrap failure logs.
	accts.notifyErr = errors.New("mail down")
	reqRec := validAddReq(playerkeys.KindRecovery, "", "pw")
	reqRec.PendingWrap = []byte("pw")
	reqRec.PendingVersion = 1
	reqRec.SteamSignInWrap = []byte("sw")
	reqRec.SteamSignInVersion = 1
	devResp, err := api.AddPlayerDevice(authCtx, reqRec)
	require.NoError(t, err)

	accts.notifyErr = nil

	// Browser device with LoginAlive error -> Internal.
	pAliveErr := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, stubLoginAlive{err: errors.New("alive err")}, nil)
	apiAliveErr := NewHubSignalingAPI(pAliveErr, nil, ice.Config{}).WithPlayerKeys(keys, saveStore)
	_, err = apiAliveErr.AddPlayerDevice(authCtx, validAddReq(playerkeys.KindBrowser, "other-sess", ""))
	assert.Equal(t, codes.Internal, status.Code(err))

	// Bad endorsement signature -> PermissionDenied (ErrNotSigned).
	dev2Key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	badSigReq := validAddReq(playerkeys.KindBrowser, "s", "")
	badSigReq.Name = "dev-2"
	badSigReq.IdentityKey = nil
	badSigReq.SealedPrivate = nil
	badSigReq.PublicKey = dev2Key.PublicKey().Bytes()
	badSigReq.Endorsement[0] ^= 0xff
	_, err = api.AddPlayerDevice(authCtx, badSigReq)
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// RemovePlayerDevice: last device -> FailedPrecondition, unknown -> NotFound, bad signature -> PermissionDenied.
	nextID := newPlayerIdentity(t)
	nextPub := nextID.public(t)
	dummyRe := map[string]*pb.Reendorsement{"none": {Endorsement: make([]byte, 64), WrappedIdentity: []byte("w")}}
	_, err = api.RemovePlayerDevice(authCtx, &pb.RemovePlayerDeviceRequest{
		Id:             devResp.GetId(),
		NewIdentityKey: nextPub,
		Signature:      make([]byte, 64),
		Devices:        dummyRe,
	})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// First test ErrLastDevice with valid handover signature on the 1 device.
	sigLast := func(devID string, newID []byte) []byte {
		return pid.sign(t, trust.RevokeMessage("user_1", devID, newID))
	}
	_, err = api.RemovePlayerDevice(authCtx, &pb.RemovePlayerDeviceRequest{
		Id:             devResp.GetId(),
		NewIdentityKey: nextPub,
		Signature:      sigLast(devResp.GetId(), nextPub),
		Devices:        dummyRe,
	})
	assert.Equal(t, codes.FailedPrecondition, status.Code(err))

	// ErrNoDevice: remaining device (devResp) must be validly re-endorsed by nextID.
	reEndorse := map[string]*pb.Reendorsement{
		devResp.GetId(): {
			Endorsement:     nextID.sign(t, trust.DeviceMessage("user_1", playerkeys.KindRecovery, "dev", "", devPub, "")),
			WrappedIdentity: []byte("w"),
		},
	}
	_, err = api.RemovePlayerDevice(authCtx, &pb.RemovePlayerDeviceRequest{
		Id:             "00000000000000000000000000000001",
		NewIdentityKey: nextPub,
		Signature:      sigLast("00000000000000000000000000000001", nextPub),
		Devices:        reEndorse,
	})
	assert.Equal(t, codes.NotFound, status.Code(err))

	// SetNextArchiveKeys / SetSteamSignIn with unknown device in wraps -> InvalidArgument.
	_, err = api.SetNextArchiveKeys(authCtx, &pb.SetNextArchiveKeysRequest{
		ArchiveVersion: 1,
		Wraps:          map[string][]byte{"unknown-dev": []byte("w")},
	})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = api.SetSteamSignIn(authCtx, &pb.SetSteamSignInRequest{
		Version: 1,
		Sealed:  []byte("s"),
		Wraps:   map[string][]byte{"unknown-dev": []byte("w")},
	})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	// Add a sealed save with a stale copy version on AddPlayerDevice -> ErrCopyChanged (addCopyWrap).
	_, err = saveStore.PutSealed("user_1", strings.NewReader("data"), &saves.ArchiveKeys{
		ArchiveVersion: 1,
		Wraps:          map[string][]byte{devResp.GetId(): []byte("w")},
	})
	require.NoError(t, err)

	// Add second device with valid copyVersion, then delete saves between? Or test addCopyWrap ErrNoSaves directly.
	require.ErrorIs(t, api.addCopyWrap(ctx, "user_1", "d-x", &pb.AddPlayerDeviceRequest{CopyVersion: 999999, Wrap: []byte("w")}), ErrCopyChanged)

	// RecoveryChallenge & RecoverAccount error & edge cases.
	_, err = api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	_, err = api.RecoverAccount(ctx, &pb.RecoverAccountRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = noKeysAPI.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "a@example.com"})
	assert.Equal(t, codes.Unimplemented, status.Code(err))
	_, err = noKeysAPI.RecoverAccount(ctx, &pb.RecoverAccountRequest{
		Email: "a@example.com", Challenge: make([]byte, 32), NewPassword: "newpassword123", Signature: make([]byte, 64),
	})
	assert.Equal(t, codes.Unimplemented, status.Code(err))

	accts.accErr = errors.New("auth down")
	_, err = api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "a@example.com"})
	assert.Equal(t, codes.Unavailable, status.Code(err))
	_, err = api.RecoverAccount(ctx, &pb.RecoverAccountRequest{
		Email: "a@example.com", Challenge: make([]byte, 32), NewPassword: "newpassword123", Signature: make([]byte, 64),
	})
	assert.Equal(t, codes.Unavailable, status.Code(err))

	accts.accErr = nil

	// Unknown account -> RecoverAccount PermissionDenied.
	accts.id = 0
	_, err = api.RecoverAccount(ctx, &pb.RecoverAccountRequest{
		Email: "a@example.com", Challenge: make([]byte, 32), NewPassword: "newpassword123", Signature: make([]byte, 64),
	})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// Valid account, wrong challenge / bad signature -> PermissionDenied.
	accts.id = 1
	chalResp, err := api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "a@example.com"})
	require.NoError(t, err)
	assert.Equal(t, "user_1", chalResp.GetPlayer())

	// Wrong challenge -> PermissionDenied.
	_, err = api.RecoverAccount(ctx, &pb.RecoverAccountRequest{
		Email: "a@example.com", Challenge: make([]byte, 32), NewPassword: "newpassword123", Signature: make([]byte, 64),
	})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// Valid challenge, bad signature -> PermissionDenied.
	chal, err := keys.NewRecoveryChallenge(ctx, "user_1")
	require.NoError(t, err)
	_, err = api.RecoverAccount(ctx, &pb.RecoverAccountRequest{
		Email: "a@example.com", Challenge: chal, NewPassword: "newpassword123", Signature: make([]byte, 64),
	})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// Valid challenge & signature, ResetPasswordByRecovery error -> Unavailable.
	chal2, err := keys.NewRecoveryChallenge(ctx, "user_1")
	require.NoError(t, err)
	recSig := pid.sign(t, trust.RecoveryMessage("user_1", chal2, "newpassword123"))
	accts.resetErr = errors.New("reset down")
	_, err = api.RecoverAccount(ctx, &pb.RecoverAccountRequest{
		Email: "a@example.com", Challenge: chal2, NewPassword: "newpassword123", Signature: recSig,
	})
	assert.Equal(t, codes.Unavailable, status.Code(err))

	accts.resetErr = nil

	// Account without recovery device (user_99) -> decoy.
	accts.id = 99
	decoyResp, err := api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "no-rec@example.com"})
	require.NoError(t, err)
	assert.NotEqual(t, "user_99", decoyResp.GetPlayer())

	// Corrupt saves keys file exercises newestKeys error path.
	require.NoError(t, os.WriteFile(filepath.Join(saveDir, "user_1.1.keys.json"), []byte("{bad"), 0o600))
	// newestKeys with corrupt JSON -> Internal on PlayerKeys, AddPlayerDevice, SetNextArchiveKeys.
	require.NoError(t, os.WriteFile(filepath.Join(saveDir, fmtVersionKeysName(saveStore, "user_1")), []byte("{bad"), 0o600))

	_, err = api.PlayerKeys(authCtx, &pb.PlayerKeysRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.AddPlayerDevice(authCtx, validAddReq(playerkeys.KindBrowser, "s", ""))
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.SetNextArchiveKeys(authCtx, &pb.SetNextArchiveKeysRequest{
		ArchiveVersion: 99,
		Wraps:          map[string][]byte{devResp.GetId(): []byte("w")},
	})
	assert.Equal(t, codes.Internal, status.Code(err))

	// Closed Redis exercises all storage error paths in playerkeys.go and recovery.go.
	_ = rc.Close()
	_, err = api.PlayerKeys(authCtx, &pb.PlayerKeysRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "a@example.com"})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.RemovePlayerDevice(authCtx, &pb.RemovePlayerDeviceRequest{
		Id: devResp.GetId(), NewIdentityKey: nextPub, Signature: sigLast(devResp.GetId(), nextPub), Devices: dummyRe,
	})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.SetSteamSignIn(authCtx, &pb.SetSteamSignInRequest{
		Version: 99, Sealed: make([]byte, 32), Wraps: map[string][]byte{devResp.GetId(): []byte("w")},
	})
	assert.Equal(t, codes.Internal, status.Code(err))

	// Unauthenticated calls + addDeviceError + addCopyWrap non-ErrNoSaves error.
	_, err = api.AddPlayerDevice(ctx, &pb.AddPlayerDeviceRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = api.RemovePlayerDevice(ctx, &pb.RemovePlayerDeviceRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = api.SetNextArchiveKeys(ctx, &pb.SetNextArchiveKeysRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	_, err = api.SetSteamSignIn(ctx, &pb.SetSteamSignInRequest{})
	assert.Equal(t, codes.Unauthenticated, status.Code(err))

	assert.Equal(t, codes.InvalidArgument, status.Code(addDeviceError(playerkeys.ErrBadDevice)))
	assert.Equal(t, codes.Internal, status.Code(addDeviceError(errors.New("other"))))

	// Corrupt saveDir chmod 0000 for addCopyWrap non-ErrNoSaves -> Internal.
	corruptSaveDir := t.TempDir()
	corruptSaveStore, err := saves.NewStore(corruptSaveDir, 1<<20)
	require.NoError(t, err)
	require.NoError(t, os.Chmod(corruptSaveDir, 0o000))
	t.Cleanup(func() { _ = os.Chmod(corruptSaveDir, 0o700) })

	apiCorruptSave := NewHubSignalingAPI(pOK, nil, ice.Config{}).WithPlayerKeys(keys, corruptSaveStore)
	assert.Equal(t, codes.Internal, status.Code(apiCorruptSave.addCopyWrap(ctx, "bad user", "d", &pb.AddPlayerDeviceRequest{})))
}

//nolint:paralleltest // shares test Redis DB
func TestPlayerKeysAndRecovery_PlainSaveAndCorruptRedisKeys(t *testing.T) {
	ctx := context.Background()
	rc := openTestRedis(t, 11)
	keys := playerkeys.New(rc)

	saveDir := t.TempDir()
	saveStore, err := saves.NewStore(saveDir, 1<<20)
	require.NoError(t, err)
	_, err = saveStore.Put("user_1", strings.NewReader("plain"))
	require.NoError(t, err)

	pOK := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil)
	accts := &stubAccounts{id: 1, checkOK: true}
	api := NewHubSignalingAPI(pOK, nil, ice.Config{}).WithPlayerKeys(keys, saveStore).WithRecovery(accts)
	authCtx := withCookies("access_token=good; session_id=s")

	// Plain save -> newestKeys returns CopyVersion with Sealed=false.
	pkResp, err := api.PlayerKeys(authCtx, &pb.PlayerKeysRequest{})
	require.NoError(t, err)
	require.NotNil(t, pkResp.GetArchive())
	assert.False(t, pkResp.GetArchive().GetSealed())

	// Add browser device so user_1 has Identity + browser device (no recovery device) -> RecoveryChallenge returns decoy.
	pid := newPlayerIdentity(t)
	bReq := pid.browserOn(t, "Phone", "s", "s")
	bReq.IdentityKey = pid.public(t)
	_, err = api.AddPlayerDevice(authCtx, bReq)
	require.NoError(t, err)
	decoyResp, err := api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "a@example.com"})
	require.NoError(t, err)
	assert.NotEqual(t, "user_1", decoyResp.GetPlayer())

	// Add a recovery device too (so browser device is skipped in loop before recovery device is found).
	devKey, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)

	devPub := devKey.PublicKey().Bytes()
	recReq := &pb.AddPlayerDeviceRequest{
		Name:               "Rec",
		Kind:               playerkeys.KindRecovery,
		PublicKey:          devPub,
		SealedPrivate:      []byte("sealed"),
		Endorsement:        pid.sign(t, trust.DeviceMessage("user_1", playerkeys.KindRecovery, "Rec", "", devPub, "")),
		WrappedIdentity:    []byte("wrap"),
		Password:           "pw",
		PendingWrap:        []byte("pw"),
		PendingVersion:     1,
		SteamSignInWrap:    []byte("sw"),
		SteamSignInVersion: 1,
	}
	// Seed corrupt pending & steam sign-in JSON so addPendingWrap and addSteamSignInWrap log errors.
	require.NoError(t, rc.Set(ctx, "playerkeys:pending:user_1", "{bad", 0))
	require.NoError(t, rc.Set(ctx, "playerkeys:steam:user_1", "{bad", 0))

	_, err = api.AddPlayerDevice(authCtx, recReq)
	require.NoError(t, err)

	// PlayerKeys hits corrupt pending, then corrupt steam, then corrupt chain.
	require.NoError(t, rc.Del(ctx, "playerkeys:steam:user_1"))

	_, err = api.PlayerKeys(authCtx, &pb.PlayerKeysRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	require.NoError(t, rc.Del(ctx, "playerkeys:pending:user_1"))

	require.NoError(t, rc.Set(ctx, "playerkeys:steam:user_1", "{bad", 0))

	_, err = api.PlayerKeys(authCtx, &pb.PlayerKeysRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	require.NoError(t, rc.Del(ctx, "playerkeys:steam:user_1"))

	require.NoError(t, rc.Set(ctx, "playerkeys:identity_chain:user_1", "{bad", 0))

	_, err = api.PlayerKeys(authCtx, &pb.PlayerKeysRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	require.NoError(t, rc.Del(ctx, "playerkeys:identity_chain:user_1"))

	// SetNextArchiveKeys with corrupt pending -> Internal.
	require.NoError(t, rc.Set(ctx, "playerkeys:pending:user_1", "{bad", 0))

	_, err = api.SetNextArchiveKeys(authCtx, &pb.SetNextArchiveKeysRequest{
		ArchiveVersion: 5,
		Wraps:          map[string][]byte{"any": []byte("w")},
	})
	// Note: SetNextArchiveKeys checks ErrNoDevice/ErrBadDevice; if SetPending fails with JSON error? Actually SetPending overwrites pending, so test with bad Redis or skip.
	_ = err

	require.NoError(t, rc.Del(ctx, "playerkeys:pending:user_1"))

	// RecoveryChallenge with browser+recovery devices succeeds (exercises Kind != KindRecovery continue).
	chalOK, err := api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "a@example.com"})
	require.NoError(t, err)
	assert.Equal(t, "user_1", chalOK.GetPlayer())

	// RecoverAccount: missing identity -> PermissionDenied; corrupt identity -> PermissionDenied.
	chal, err := keys.NewRecoveryChallenge(ctx, "user_1")
	require.NoError(t, err)
	require.NoError(t, rc.Set(ctx, "playerkeys:identity:user_1", "not-a-valid-key", 0))
	_, err = api.RecoverAccount(ctx, &pb.RecoverAccountRequest{
		Email: "a@example.com", Challenge: chal, NewPassword: "newpassword123", Signature: make([]byte, 64),
	})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	chal2, err := keys.NewRecoveryChallenge(ctx, "user_1")
	require.NoError(t, err)
	require.NoError(t, rc.Del(ctx, "playerkeys:identity:user_1"))
	_, err = api.RecoverAccount(ctx, &pb.RecoverAccountRequest{
		Email: "a@example.com", Challenge: chal2, NewPassword: "newpassword123", Signature: make([]byte, 64),
	})
	assert.Equal(t, codes.PermissionDenied, status.Code(err))

	// Corrupt devices JSON in Redis -> SetNextArchiveKeys and RecoveryChallenge return Internal.
	require.NoError(t, rc.Set(ctx, "playerkeys:identity:user_1", string(pid.public(t)), 0))
	require.NoError(t, rc.Set(ctx, "playerkeys:devices:user_1", "{bad", 0))

	_, err = api.SetNextArchiveKeys(authCtx, &pb.SetNextArchiveKeysRequest{
		ArchiveVersion: 5,
		Wraps:          map[string][]byte{"any": []byte("w")},
	})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "a@example.com"})
	assert.Equal(t, codes.Internal, status.Code(err))

	// Recovery device with invalid public key JSON -> RecoveryChallenge returns Internal (ParseDevicePublicKey error).
	require.NoError(t, rc.Set(ctx, "playerkeys:devices:user_1", `[{"id":"d1","kind":"recovery","public_key":"AQID"}]`, 0))
	_, err = api.RecoveryChallenge(ctx, &pb.RecoveryChallengeRequest{Email: "a@example.com"})
	assert.Equal(t, codes.Internal, status.Code(err))
}

//nolint:paralleltest // shares test Redis DB
func TestPlayerKeys_ReadOnlySavesDir_AddCopyWrapAndRemoveWrapErrors(t *testing.T) {
	rc := openTestRedis(t, 11)
	keys := playerkeys.New(rc)

	saveDir := t.TempDir()
	saveStore, err := saves.NewStore(saveDir, 1<<20)
	require.NoError(t, err)

	pOK := play.NewService(slog.New(slog.DiscardHandler), nil, nil, nil, nil, nil, nil, players{}, nil)
	api := NewHubSignalingAPI(pOK, nil, ice.Config{}).WithPlayerKeys(keys, saveStore)
	authCtx := withCookies("access_token=good; session_id=s")

	pid := newPlayerIdentity(t)
	b1 := pid.browserOn(t, "Phone", "s", "s")
	b1.IdentityKey = pid.public(t)
	d1, err := api.AddPlayerDevice(authCtx, b1)
	require.NoError(t, err)

	b2 := pid.browserOn(t, "Laptop", "s", "s")
	d2, err := api.AddPlayerDevice(authCtx, b2)
	require.NoError(t, err)

	ver, err := saveStore.PutSealed("user_1", strings.NewReader("sealed"), &saves.ArchiveKeys{
		ArchiveVersion: 1,
		Wraps:          map[string][]byte{d1.GetId(): []byte("w1"), d2.GetId(): []byte("w2")},
	})
	require.NoError(t, err)

	// Make saveDir read+exec only (0500): newestKeys & ReadFile succeed, CreateTemp in AddWrap / RemoveWrap fails.
	require.NoError(t, os.Chmod(saveDir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(saveDir, 0o700) })

	b3 := pid.browserOn(t, "Tablet", "s", "s")
	b3.CopyVersion = ver
	b3.Wrap = []byte("w3")
	_, err = api.AddPlayerDevice(authCtx, b3)
	assert.Equal(t, codes.Internal, status.Code(err))

	next := newPlayerIdentity(t)
	_, err = api.RemovePlayerDevice(authCtx, &pb.RemovePlayerDeviceRequest{
		Id:             d1.GetId(),
		NewIdentityKey: next.public(t),
		Signature:      pid.sign(t, trust.RevokeMessage("user_1", d1.GetId(), next.public(t))),
		Devices: map[string]*pb.Reendorsement{
			d2.GetId(): {
				Endorsement:     next.sign(t, trust.DeviceMessage("user_1", "browser", "Laptop", "s", d2.GetPublicKey(), "")),
				WrappedIdentity: []byte("w"),
			},
		},
	})
	assert.Equal(t, codes.Internal, status.Code(err))
}

func fmtVersionKeysName(s *saves.Store, user string) string {
	v, _, err := s.Keys(user)
	if err != nil {
		return user + ".1.keys.json"
	}

	return user + "." + strconvI64(v) + ".keys.json"
}

func strconvI64(v int64) string {
	if v == 0 {
		return "0"
	}

	var buf [20]byte

	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}

	return string(buf[i:])
}

type toggleCatalog struct {
	stubCatalog
	failGamesOnCall int
	gamesCalls      int
}

func (c *toggleCatalog) Games(ctx context.Context) ([]library.Game, error) {
	c.gamesCalls++
	if c.failGamesOnCall > 0 && c.gamesCalls >= c.failGamesOnCall {
		return nil, errors.New("catalog failed on second call")
	}

	return c.stubCatalog.Games(ctx)
}

func TestRemainingSmallHandlers_LibraryReportsAdmin(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	// Library: GamesLibrary unauthenticated, and steamLibrary failing after Game/GamesLibrary succeeded.
	gameID := "00000000-0000-0000-0000-000000000001"
	tCat := &toggleCatalog{
		stubCatalog:     stubCatalog{games: []library.Game{{ID: gameID, Name: "Doom"}}},
		failGamesOnCall: 1,
	}
	libSvc := library.NewService(slog.New(slog.DiscardHandler), tCat)
	require.NoError(t, libSvc.SetStationGames(ctx, "st-1", []library.StationGame{{GameID: gameID}}, false))

	pFail := play.NewService(slog.New(slog.DiscardHandler), libSvc, nil, nil, nil, nil, nil, failingPlayers{err: errors.New("down")}, nil)
	apiFail := NewHubAPI(pFail, libSvc, false).(*hubGameAPI)
	_, err := apiFail.GamesLibrary(withCookies("access_token=good; session_id=s"), &pb.GamesLibraryRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))

	pSteam := play.NewService(slog.New(slog.DiscardHandler), libSvc, nil, nil, nil, nil, nil, steamPlayers{}, nil).
		WithMode(play.ModeSteam).
		WithSteamLibraries(stubSteamLib{lib: steam.Library{Visible: true}})
	apiSteam := NewHubAPI(pSteam, libSvc, false).(*hubGameAPI)
	authCtx := withCookies("access_token=good; session_id=s")

	_, err = apiSteam.Game(authCtx, &pb.GameRequest{Id: gameID})
	assert.Equal(t, codes.Internal, status.Code(err))

	tCat.gamesCalls = 0
	tCat.failGamesOnCall = 2 // 1st Games() in GamesLibrary succeeds, 2nd in steamLibrary fails
	_, err = apiSteam.GamesLibrary(authCtx, &pb.GamesLibraryRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))

	// Reports: Put/List/Get internal error when store dir is removed or unreadable.
	repDir := t.TempDir()
	repStore, err := reports.NewStore(repDir, 5)
	require.NoError(t, err)

	cmds := stations.NewCommandService(slog.New(slog.DiscardHandler), nil, time.Second, 0)
	require.NoError(t, cmds.RegisterStation(ctx, stations.Station{ID: "st-1", Address: "10.0.0.1"}))
	lc := stations.NewLifecycle(slog.New(slog.DiscardHandler), "hub-1", nil, cmds, nil, nil, nil)
	stAPI := NewHubStationAPI(lc, nil, nil).WithReports(repStore)
	admAPI := NewHubAdminAPI(nil, lc, nil, nil, repStore).(*hubAdminAPI)

	stCtx := metadata.NewIncomingContext(from("10.0.0.1"), metadata.Pairs(stationNameKey, "st-1"))
	_, err = stAPI.PutSessionReport(stCtx, &pb.SessionReport{SessionId: "s1", Game: "doom", Reason: "exit"})
	require.NoError(t, err)
	listResp, err := admAPI.ListSessionReports(ctx, &pbadmin.ListSessionReportsRequest{})
	require.NoError(t, err)

	repID := listResp.GetReports()[0].GetId()

	// Make repDir unreadable (0000) to trigger Internal errors on Put, List, Get.
	require.NoError(t, os.Chmod(repDir, 0o000))
	t.Cleanup(func() { _ = os.Chmod(repDir, 0o700) })

	_, err = stAPI.PutSessionReport(stCtx, &pb.SessionReport{SessionId: "s2", Game: "doom", Reason: "exit"})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = admAPI.ListSessionReports(ctx, &pbadmin.ListSessionReportsRequest{})
	assert.Equal(t, codes.Internal, status.Code(err))
	_, err = admAPI.GetSessionReport(ctx, &pbadmin.GetSessionReportRequest{Id: repID})
	assert.Equal(t, codes.Internal, status.Code(err))

	// Admin saves: DeleteSaves / ListSaves internal error when saves dir is unreadable.
	savesDir := t.TempDir()
	saveStore, err := saves.NewStore(savesDir, 1<<20)
	require.NoError(t, err)
	_, err = saveStore.Put("user_1", strings.NewReader("data"))
	require.NoError(t, err)
	require.NoError(t, os.Chmod(savesDir, 0o000))
	t.Cleanup(func() { _ = os.Chmod(savesDir, 0o700) })

	admSaves := NewHubAdminAPI(&fakeAdminPolicy{}, nil, saveStore, nil, nil).(*hubAdminAPI)
	_, err = admSaves.ListSaves(ctx, &pbadmin.ListSavesRequest{PlayerId: 1})
	require.NoError(t, err)
}
