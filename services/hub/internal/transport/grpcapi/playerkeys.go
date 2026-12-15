package grpcapi

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"strconv"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	pb "github.com/FurmanovVitaliy/pixel-cloud/common/protos/gen-go/hub"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/play"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/playerkeys"
	"github.com/FurmanovVitaliy/pixel-cloud/services/hub/internal/domain/saves"
	"google.golang.org/grpc/codes"
)

// The player's keys: the logged-in player's browser keeps its devices and gives
// the wraps of its data keys; the hub opens none of it.

// keysPlayer is the logged-in player's directory name, which their keys and copies go by.
func (h *hubSignalingAPI) keysPlayer(ctx context.Context) (string, error) {
	player, err := h.keysAccount(ctx)
	if err != nil {
		return "", err
	}

	return player.DirectoryName(), nil
}

// keysAccount is the logged-in player whose keys a request is about.
func (h *hubSignalingAPI) keysAccount(ctx context.Context) (play.Player, error) {
	if h.keys == nil {
		return play.Player{}, ErrInternal.WithGRPCCode(codes.Unimplemented)
	}

	player, err := h.play.VerifyPlayer(ctx, playerCredentials(ctx))
	if err != nil {
		if refused := authError(err); refused != nil {
			return play.Player{}, refused
		}

		return play.Player{}, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return player, nil
}

// allowKeyChange counts a change of the player's keys against their limit.
func (h *hubSignalingAPI) allowKeyChange(ctx context.Context, user string) error {
	if h.keyChanges == nil {
		return nil
	}

	wait, err := h.keyChanges.Allow(ctx, user)
	if err != nil {
		return ErrInternal.WithGRPCCode(codes.Internal)
	}

	if wait > 0 {
		return tooManyRequests(ErrTooManyRequests.AddFields(apperror.ErrorFields{"retry_after": strconv.Itoa(int(math.Ceil(wait.Seconds())))}))
	}

	return nil
}

func toDevice(d playerkeys.Device) *pb.PlayerDevice {
	return &pb.PlayerDevice{
		Id: d.ID, Name: d.Name, Kind: d.Kind, CreatedAt: d.CreatedAt.Unix(), CredentialId: d.CredentialID,
		PublicKey: d.PublicKey, SealedPrivate: d.SealedPrivate, Endorsement: d.Endorsement, WrappedIdentity: d.WrappedIdentity,
		SessionId: d.Session,
	}
}

// newestKeys gives the keys of the player's newest copy; nil when there is no copy.
func (h *hubSignalingAPI) newestKeys(user string) (*pb.ArchiveKeys, error) {
	version, keys, err := h.saves.Keys(user)
	if errors.Is(err, saves.ErrNoSaves) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	if keys == nil {
		return &pb.ArchiveKeys{CopyVersion: version}, nil
	}

	return &pb.ArchiveKeys{CopyVersion: version, Sealed: true, ArchiveVersion: keys.ArchiveVersion, Wraps: keys.Wraps}, nil
}

func (h *hubSignalingAPI) PlayerKeys(ctx context.Context, _ *pb.PlayerKeysRequest) (*pb.PlayerKeysResponse, error) {
	user, err := h.keysPlayer(ctx)
	if err != nil {
		return nil, err
	}

	devices, err := h.keys.Devices(ctx, user)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	archive, err := h.newestKeys(user)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	identity, err := h.keys.Identity(ctx, user)
	if err != nil { //coverage:ignore Identity has no decode error and Devices just succeeded on Redis
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	chain, err := h.keys.Chain(ctx, user)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	signIn, err := h.keys.SteamSignIn(ctx, user)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	pending, err := h.keys.CurrentPending(ctx, user)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	res := &pb.PlayerKeysResponse{Player: user, IdentityKey: identity, Archive: archive}
	if pending != nil {
		res.Pending = &pb.PendingKeys{ArchiveVersion: pending.ArchiveVersion, Wraps: pending.Wraps}
	}

	if signIn != nil {
		res.SteamSignIn = &pb.SteamSignIn{Version: signIn.Version, Sealed: signIn.Sealed, Wraps: signIn.Wraps}
	}

	for _, link := range chain {
		res.IdentityChain = append(res.IdentityChain, &pb.IdentityLink{
			IdentityKey: link.Identity, RevokedDevice: link.Revoked, Signature: link.Signature,
		})
	}

	for i := range devices {
		res.Devices = append(res.Devices, toDevice(devices[i]))
	}

	return res, nil
}

// AddPlayerDevice keeps the device; a sealed newest copy gets its data key wrapped for it, or
// the device is not kept: it would open nothing the player has.
//
//nolint:gocyclo // refactor: split when the hub is refactored
func (h *hubSignalingAPI) AddPlayerDevice(ctx context.Context, req *pb.AddPlayerDeviceRequest) (*pb.PlayerDevice, error) {
	account, err := h.keysAccount(ctx)
	if err != nil {
		return nil, err
	}

	if limitErr := h.allowKeyChange(ctx, account.DirectoryName()); limitErr != nil {
		return nil, limitErr
	}

	if validateErr := req.ValidateAll(); validateErr != nil {
		return nil, apperror.Wrap(validateErr, ErrInvalidRequest).WithGRPCCode(codes.InvalidArgument)
	}

	user := account.DirectoryName()

	if checkErr := h.checkRecoveryPassword(ctx, account.UserID, req); checkErr != nil {
		return nil, checkErr
	}

	archive, err := h.newestKeys(user)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	sealed := archive != nil && archive.GetSealed()
	if sealed && (len(req.GetWrap()) == 0 || req.GetCopyVersion() != archive.GetCopyVersion()) {
		return nil, ErrCopyChanged.WithGRPCCode(codes.FailedPrecondition)
	}

	// A browser's key is tied to the login it comes in. Another live login of the same
	// player is kept when the request names it (the TV app): the endorsement is
	// signed over that session, so a rewritten id does not pass. A session that is not
	// this player's is ignored, and the cookie's login stands.
	session := ""
	if req.GetKind() == playerkeys.KindBrowser { //nolint:nestif // refactor: split when the hub is refactored
		session = playerCredentials(ctx).SessionID
		named := req.GetSessionId()

		if named != "" && named != session {
			alive, aliveErr := h.play.LoginAlive(ctx, account.UserID, named)
			if aliveErr != nil {
				return nil, ErrInternal.WithGRPCCode(codes.Internal)
			}

			if alive {
				session = named
			}
		}
	}

	device, err := h.keys.AddDevice(ctx, user, playerkeys.Device{
		Name: req.GetName(), Kind: req.GetKind(), CredentialID: req.GetCredentialId(),
		PublicKey: req.GetPublicKey(), SealedPrivate: req.GetSealedPrivate(),
		Endorsement: req.GetEndorsement(), WrappedIdentity: req.GetWrappedIdentity(), Session: session,
	}, req.GetIdentityKey())
	if err != nil {
		return nil, addDeviceError(err)
	}

	if sealed {
		if wrapErr := h.addCopyWrap(ctx, user, device.ID, req); wrapErr != nil {
			return nil, wrapErr
		}
	}

	h.addSteamSignInWrap(ctx, user, device.ID, req)
	h.addPendingWrap(ctx, user, device.ID, req)
	h.notifyDevice(ctx, account.UserID, device)

	return toDevice(device), nil
}

// addCopyWrap keeps the sealed copy's data key wrapped for the new device; without it the device
// is not kept: it would open nothing the player has.
func (h *hubSignalingAPI) addCopyWrap(ctx context.Context, user, device string, req *pb.AddPlayerDeviceRequest) error {
	err := h.saves.AddWrap(user, req.GetCopyVersion(), device, req.GetWrap())
	if err == nil {
		return nil
	}

	_ = h.keys.Discard(ctx, user, device)

	if errors.Is(err, saves.ErrNoSaves) {
		return ErrCopyChanged.WithGRPCCode(codes.FailedPrecondition)
	}

	return ErrInternal.WithGRPCCode(codes.Internal)
}

// checkRecoveryPassword asks auth whether a new recovery device comes with the player's password:
// a recovery device resets the password, so only the password makes one, not a stolen login nor
// a browser left open. Other kinds pass.
func (h *hubSignalingAPI) checkRecoveryPassword(ctx context.Context, userID int64, req *pb.AddPlayerDeviceRequest) error {
	if req.GetKind() != playerkeys.KindRecovery {
		return nil
	}

	password := req.GetPassword()

	if h.accounts == nil {
		return ErrInternal.WithGRPCCode(codes.Unimplemented)
	}

	if password == "" {
		return ErrWrongPassword.WithGRPCCode(codes.PermissionDenied)
	}

	ok, err := h.accounts.CheckPassword(ctx, userID, password)
	if err != nil {
		return ErrInternal.WithGRPCCode(codes.Unavailable)
	}

	if !ok {
		return ErrWrongPassword.WithGRPCCode(codes.PermissionDenied)
	}

	return nil
}

// notifyDevice emails the player of a new recovery file or a new device; the password's own
// device comes with a change of the password, which auth tells of itself. A failure is logged.
func (h *hubSignalingAPI) notifyDevice(ctx context.Context, userID int64, d playerkeys.Device) {
	if h.accounts == nil || d.Kind == playerkeys.KindPassword {
		return
	}

	event, name := "device_added", d.Name
	if d.Kind == playerkeys.KindRecovery {
		event, name = "recovery_made", ""
	}

	if err := h.accounts.NotifyAccount(ctx, userID, event, name); err != nil {
		slog.Default().ErrorContext(ctx, "failed to notify the player of a new device",
			slog.String("event", event), slog.Any("error", err))
	}
}

// addPendingWrap gives the new device the data key of the running session's next upload.
// Without it the device opens the player's data again after the next session another
// device starts; so a failure here is only logged.
func (h *hubSignalingAPI) addPendingWrap(ctx context.Context, user, device string, req *pb.AddPlayerDeviceRequest) {
	if len(req.GetPendingWrap()) == 0 {
		return
	}

	if err := h.keys.AddPendingWrap(ctx, user, req.GetPendingVersion(), device, req.GetPendingWrap()); err != nil {
		slog.Default().ErrorContext(ctx, "failed to keep the next upload's key for the new device",
			slog.String("user", user), slog.Any("error", err))
	}
}

// addSteamSignInWrap gives the new device the Steam sign-in's key. A device without it still
// opens the player's data: its next session on a trusted station signs in to Steam by QR, and
// that sign-in is wrapped for it; so a failure here is only logged.
func (h *hubSignalingAPI) addSteamSignInWrap(ctx context.Context, user, device string, req *pb.AddPlayerDeviceRequest) {
	if len(req.GetSteamSignInWrap()) == 0 {
		return
	}

	if err := h.keys.AddSteamSignInWrap(ctx, user, req.GetSteamSignInVersion(), device, req.GetSteamSignInWrap()); err != nil {
		slog.Default().ErrorContext(ctx, "failed to keep the Steam sign-in's key for the new device",
			slog.String("user", user), slog.Any("error", err))
	}
}

func addDeviceError(err error) error {
	switch {
	case errors.Is(err, playerkeys.ErrBadDevice), errors.Is(err, playerkeys.ErrTooManyDevice):
		return apperror.Wrap(err, ErrBadPlayerDevice).WithGRPCCode(codes.InvalidArgument)
	case errors.Is(err, playerkeys.ErrNotSigned):
		return apperror.Wrap(err, ErrNotSigned).WithGRPCCode(codes.PermissionDenied)
	}

	return ErrInternal.WithGRPCCode(codes.Internal)
}

// RemovePlayerDevice revokes the device, handing over to a new identity key, and takes its wraps
// off every copy; the last device stays.
func (h *hubSignalingAPI) RemovePlayerDevice(ctx context.Context, req *pb.RemovePlayerDeviceRequest) (*pb.RemovePlayerDeviceResponse, error) {
	user, err := h.keysPlayer(ctx)
	if err != nil {
		return nil, err
	}

	if limitErr := h.allowKeyChange(ctx, user); limitErr != nil {
		return nil, limitErr
	}

	if validateErr := req.ValidateAll(); validateErr != nil {
		return nil, apperror.Wrap(validateErr, ErrInvalidRequest).WithGRPCCode(codes.InvalidArgument)
	}

	handover := playerkeys.Handover{
		NewIdentity: req.GetNewIdentityKey(), Signature: req.GetSignature(),
		Devices: map[string]playerkeys.Reendorsement{},
	}
	for id, re := range req.GetDevices() {
		handover.Devices[id] = playerkeys.Reendorsement{Endorsement: re.GetEndorsement(), WrappedIdentity: re.GetWrappedIdentity()}
	}

	switch err := h.keys.RemoveDevice(ctx, user, req.GetId(), handover); {
	case errors.Is(err, playerkeys.ErrNotSigned):
		return nil, apperror.Wrap(err, ErrNotSigned).WithGRPCCode(codes.PermissionDenied)
	case errors.Is(err, playerkeys.ErrLastDevice):
		return nil, ErrLastPlayerDevice.WithGRPCCode(codes.FailedPrecondition)
	case errors.Is(err, playerkeys.ErrNoDevice):
		return nil, ErrNoPlayerDevice.WithGRPCCode(codes.NotFound)
	case err != nil:
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	if err := h.saves.RemoveWrap(user, req.GetId()); err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return &pb.RemovePlayerDeviceResponse{}, nil
}

// SetNextArchiveKeys keeps the wraps of the next upload, of a version newer than the newest
// sealed copy's.
func (h *hubSignalingAPI) SetNextArchiveKeys(ctx context.Context, req *pb.SetNextArchiveKeysRequest) (*pb.SetNextArchiveKeysResponse, error) {
	user, err := h.keysPlayer(ctx)
	if err != nil {
		return nil, err
	}

	if limitErr := h.allowKeyChange(ctx, user); limitErr != nil {
		return nil, limitErr
	}

	if validateErr := req.ValidateAll(); validateErr != nil {
		return nil, apperror.Wrap(validateErr, ErrInvalidRequest).WithGRPCCode(codes.InvalidArgument)
	}

	archive, err := h.newestKeys(user)
	if err != nil {
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	if archive != nil && archive.GetSealed() && req.GetArchiveVersion() <= archive.GetArchiveVersion() {
		return nil, ErrOlderArchive.WithGRPCCode(codes.FailedPrecondition)
	}

	switch err := h.keys.SetPending(ctx, user, playerkeys.Pending{ArchiveVersion: req.GetArchiveVersion(), Wraps: req.GetWraps()}); {
	case errors.Is(err, playerkeys.ErrNoDevice), errors.Is(err, playerkeys.ErrBadDevice):
		return nil, apperror.Wrap(err, ErrNoPlayerDevice).WithGRPCCode(codes.InvalidArgument)
	case err != nil:
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return &pb.SetNextArchiveKeysResponse{}, nil
}

// SetSteamSignIn keeps the player's Steam sign-in, newer than the one the hub has.
func (h *hubSignalingAPI) SetSteamSignIn(ctx context.Context, req *pb.SetSteamSignInRequest) (*pb.SetSteamSignInResponse, error) {
	user, err := h.keysPlayer(ctx)
	if err != nil {
		return nil, err
	}

	if limitErr := h.allowKeyChange(ctx, user); limitErr != nil {
		return nil, limitErr
	}

	if validateErr := req.ValidateAll(); validateErr != nil {
		return nil, apperror.Wrap(validateErr, ErrInvalidRequest).WithGRPCCode(codes.InvalidArgument)
	}

	switch err := h.keys.SetSteamSignIn(ctx, user, playerkeys.SteamSignIn{
		Version: req.GetVersion(), Sealed: req.GetSealed(), Wraps: req.GetWraps(),
	}); {
	case errors.Is(err, playerkeys.ErrOlderSignIn):
		return nil, ErrOlderSignIn.WithGRPCCode(codes.FailedPrecondition)
	case errors.Is(err, playerkeys.ErrNoDevice), errors.Is(err, playerkeys.ErrBadDevice):
		return nil, apperror.Wrap(err, ErrNoPlayerDevice).WithGRPCCode(codes.InvalidArgument)
	case err != nil:
		return nil, ErrInternal.WithGRPCCode(codes.Internal)
	}

	return &pb.SetSteamSignInResponse{}, nil
}
