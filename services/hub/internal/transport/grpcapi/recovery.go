package grpcapi

import (
	"context"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/common/trust"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/playerkeys"
	"google.golang.org/grpc/codes"
)

// RecoveryAccounts is what the hub asks auth about an account: the account of an email
// for a reset with the recovery file (0 for none), the reset itself, the password a new recovery
// device is made with, and the notices of changes to the keys.
type RecoveryAccounts interface {
	RecoveryAccount(ctx context.Context, email string) (int64, error)
	ResetPasswordByRecovery(ctx context.Context, userID int64, newPassword string) error
	CheckPassword(ctx context.Context, userID int64, password string) (bool, error)
	NotifyAccount(ctx context.Context, userID int64, event, deviceName string) error
}

// WithRecovery makes the api reset passwords with the recovery file.
func (h *hubSignalingAPI) WithRecovery(accounts RecoveryAccounts) *hubSignalingAPI {
	h.accounts = accounts
	h.decoyKey = make([]byte, 32)
	_, _ = rand.Read(h.decoyKey)

	return h
}

// sealedRecoverySize is the size of a recovery device's sealed private key: a PKCS#8 P-256 key
// under AES-GCM, as the browser seals it. A decoy has it too.
const sealedRecoverySize = 166

// wrappedIdentitySize is the size of the identity key wrapped for a device: an ephemeral public
// key, a nonce, the PKCS#8 key and the AES-GCM tag.
const wrappedIdentitySize = 231

// RecoveryChallenge gives the account's recovery device and a one-time challenge wrapped for it:
// only the recovery file's key opens the challenge, not any device holding the identity key. An
// email of no account, or of one without a recovery device, gets a decoy of the same shape: no
// file opens it.
func (h *hubSignalingAPI) RecoveryChallenge(ctx context.Context, req *pb.RecoveryChallengeRequest) (*pb.RecoveryChallengeResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, apperror.Wrap(err, ErrInvalidRequest).WithGRPCCode(codes.InvalidArgument)
	}

	if h.keys == nil || h.accounts == nil {
		return nil, ErrInternal.WithGRPCCode(codes.Unimplemented)
	}

	email := strings.ToLower(strings.TrimSpace(req.GetEmail()))

	id, err := h.accounts.RecoveryAccount(ctx, email)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Unavailable)
	}

	if id > 0 {
		player := play.Player{UserID: id}.DirectoryName()

		res, found, err := h.recoveryOf(ctx, player)
		if err != nil {
			return nil, ErrInternal.WithGRPCCode(codes.Internal)
		}

		if found {
			return res, nil
		}
	}

	return h.decoy(email), nil
}

func (h *hubSignalingAPI) recoveryOf(ctx context.Context, player string) (*pb.RecoveryChallengeResponse, bool, error) {
	identity, err := h.keys.Identity(ctx, player)
	if err != nil || identity == nil {
		return nil, false, err
	}

	devices, err := h.keys.Devices(ctx, player)
	if err != nil {
		return nil, false, err
	}

	for i := range devices {
		if devices[i].Kind != playerkeys.KindRecovery {
			continue
		}

		device, err := trust.ParseDevicePublicKey(devices[i].PublicKey)
		if err != nil {
			return nil, false, err
		}

		challenge, err := h.keys.NewRecoveryChallenge(ctx, player)
		if err != nil { //coverage:ignore Identity and Devices just succeeded on Redis
			return nil, false, err
		}

		wrapped, err := trust.WrapRecoveryChallenge(device, challenge, player)
		if err != nil { //coverage:ignore device was just parsed as valid P-256 and challenge is 32 bytes
			return nil, false, err
		}

		return &pb.RecoveryChallengeResponse{
			Player: player, IdentityKey: identity, Device: toDevice(devices[i]), WrappedChallenge: wrapped,
		}, true, nil
	}

	return nil, false, nil
}

// decoy is the answer for an email without a recovery device: the same email gets the same
// player, device and keys while the hub runs, all of them valid P-256 points, and a fresh wrapped
// challenge every time. It does not hide everything: the player's number is made up.
func (h *hubSignalingAPI) decoy(email string) *pb.RecoveryChallengeResponse {
	stream := func(label string, n int) []byte {
		out := make([]byte, 0, n)
		for i := 0; len(out) < n; i++ {
			mac := hmac.New(sha256.New, h.decoyKey)
			_, _ = fmt.Fprintf(mac, "%s\x00%s\x00%d", label, email, i)
			out = mac.Sum(out)
		}

		return out[:n]
	}

	point := func(label string) *ecdh.PrivateKey {
		for i := 0; ; i++ {
			if key, err := ecdh.P256().NewPrivateKey(stream(fmt.Sprintf("%s %d", label, i), 32)); err == nil {
				return key
			}
		}
	}

	player := fmt.Sprintf("user_%d", 1000+binary.BigEndian.Uint32(stream("player", 4))%9000)
	device := point("device")

	challenge := make([]byte, playerkeys.RecoveryChallengeSize)
	_, _ = rand.Read(challenge)
	wrapped, _ := trust.WrapRecoveryChallenge(device.PublicKey(), challenge, player)

	return &pb.RecoveryChallengeResponse{
		Player:           player,
		IdentityKey:      point("identity").PublicKey().Bytes(),
		WrappedChallenge: wrapped,
		Device: &pb.PlayerDevice{
			Id: hex.EncodeToString(stream("id", 16)), Name: "Recovery file", Kind: playerkeys.KindRecovery,
			PublicKey: device.PublicKey().Bytes(), SealedPrivate: stream("sealed", sealedRecoverySize),
			Endorsement: stream("endorsement", trust.IdentitySignatureSize), WrappedIdentity: stream("wrapped", wrappedIdentitySize),
		},
	}
}

// RecoverAccount resets the password on the challenge, which only the recovery file's key opens,
// and the identity key's signature of it and the new login value. Every failure answers the same.
func (h *hubSignalingAPI) RecoverAccount(ctx context.Context, req *pb.RecoverAccountRequest) (*pb.RecoverAccountResponse, error) {
	if err := req.ValidateAll(); err != nil {
		return nil, apperror.Wrap(err, ErrInvalidRequest).WithGRPCCode(codes.InvalidArgument)
	}

	if h.keys == nil || h.accounts == nil {
		return nil, ErrInternal.WithGRPCCode(codes.Unimplemented)
	}

	failed := ErrRecoveryFailed.WithGRPCCode(codes.PermissionDenied)

	id, err := h.accounts.RecoveryAccount(ctx, strings.ToLower(strings.TrimSpace(req.GetEmail())))
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Unavailable)
	}

	if id <= 0 {
		return nil, failed
	}

	player := play.Player{UserID: id}.DirectoryName()

	if takeErr := h.keys.TakeRecoveryChallenge(ctx, player, req.GetChallenge()); takeErr != nil {
		return nil, failed
	}

	raw, err := h.keys.Identity(ctx, player)
	if err != nil || raw == nil {
		return nil, failed
	}

	identity, err := trust.ParseIdentityKey(raw)
	if err != nil {
		return nil, failed
	}

	if !trust.VerifyIdentitySignature(identity, trust.RecoveryMessage(player, req.GetChallenge(), req.GetNewPassword()), req.GetSignature()) {
		return nil, failed
	}

	if resetErr := h.accounts.ResetPasswordByRecovery(ctx, id, req.GetNewPassword()); resetErr != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Unavailable)
	}

	return &pb.RecoverAccountResponse{}, nil
}
