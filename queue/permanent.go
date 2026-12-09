package queue

import "errors"

// ErrPermanent marks a handler error that can never succeed, sending the message straight to the DLQ.
var ErrPermanent = errors.New("permanent failure")

// Permanent wraps a non-nil err so the consumer routes the message straight to the DLQ.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

type permanentError struct {
	err error
}

func (e *permanentError) Error() string { return e.err.Error() }

func (e *permanentError) Unwrap() error { return e.err }

// Is reports true for ErrPermanent so errors.Is(err, ErrPermanent) matches.
func (e *permanentError) Is(target error) bool { return target == ErrPermanent }

// WithAttempt wraps a non-nil err with the handler's attempt, the retry-ladder index.
func WithAttempt(attempt int, err error) error {
	if err == nil {
		return nil
	}
	return &attemptError{attempt: attempt, err: err}
}

// AttemptOf reports the business attempt recorded by WithAttempt, if any.
func AttemptOf(err error) (int, bool) {
	var attemptErr *attemptError
	if errors.As(err, &attemptErr) {
		return attemptErr.attempt, true
	}
	return 0, false
}

type attemptError struct {
	attempt int
	err     error
}

func (e *attemptError) Error() string { return e.err.Error() }

func (e *attemptError) Unwrap() error { return e.err }
