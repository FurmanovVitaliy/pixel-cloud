package link

import (
	"context"
	"errors"
	"time"
)

// permanentError is a failure that another attempt would not change.
type permanentError struct{ err error }

func (e permanentError) Error() string { return e.err.Error() }
func (e permanentError) Unwrap() error { return e.err }

// permanent marks err as a failure DoWithRetryContext does not try again; it returns err itself.
func permanent(err error) error { return permanentError{err} }

// doWithRetry is a context-aware version of DoWithRetry
// It respects context cancellation and returns immediately when context is done, and at once
// with the error fn marked permanent.
func doWithRetry(ctx context.Context, fn func() error, attempts int, delay time.Duration) error {
	var err error

	for attempts > 0 {
		// Check context before attempting
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if err = fn(); err != nil {
			if p, ok := errors.AsType[permanentError](err); ok {
				return p.err
			}

			attempts--
			if attempts > 0 {
				// Wait with context awareness
				select {
				case <-time.After(delay):
					continue
				case <-ctx.Done():
					return ctx.Err()
				}
			}

			continue
		}

		return nil
	}

	return err
}
