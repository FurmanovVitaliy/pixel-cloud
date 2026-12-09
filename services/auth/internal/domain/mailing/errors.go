package mailing

import "github.com/FurmanovVitaliy/go-structured-errors/apperror"

// The errors of the emailed codes.
var (
	ErrBadCode = apperror.New("auth-service", "AS-022", "the code is wrong or has expired")
	ErrTooSoon = apperror.New("auth-service", "AS-023", "too many emails, wait a little")
)
