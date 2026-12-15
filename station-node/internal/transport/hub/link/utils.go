package link

import (
	"context"
	"time"

	"github.com/FurmanovVitaliy/go-structured-errors/apperror"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

//	╭────────────────────────────╮
//	│       Utility Methods      │
//	╰────────────────────────────╯

// isRetryableError tells whether a failed call to the hub is worth another attempt: not when the
// hub refused it for good (its credentials, its arguments, or a station it does not know).
func (c *Interlink) isRetryableError(err error) bool {
	switch status.Code(err) {
	case codes.Unauthenticated, codes.PermissionDenied, codes.InvalidArgument, codes.NotFound:
		return false
	default:
		return true
	}
}

// sendWithin runs send, a Send on a stream, for no longer than timeout: one still going then is
// ended with abort, which cancels the stream, and waited for, so no Send runs beside the
// stream's CloseSend.
func sendWithin(ctx context.Context, timeout time.Duration, send func() error, abort context.CancelFunc) error {
	sendCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	errCh := make(chan error, 1)

	go func() { errCh <- send() }()

	select {
	case err := <-errCh:
		return err
	case <-sendCtx.Done():
		if abort != nil {
			abort()
		}

		// The send ends with the stream; its error only repeats why.
		if err := <-errCh; err == nil { //coverage:ignore a send that went through just as its time ran out
			return nil // it went just in time
		}

		return apperror.Wrap(sendCtx.Err(), ErrMessageSendFailed)
	}
}
