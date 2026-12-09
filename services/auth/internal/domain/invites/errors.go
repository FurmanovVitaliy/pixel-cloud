package invites

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// ErrInvalidInvite is a code no unused, unexpired invite has.
var ErrInvalidInvite = apperror.New("auth-service", "AS-013", "the invite code is unknown, expired or used")
