// Package clierr defines the CLI's typed exit-code contract: 0 success,
// 1 assertion/check failure (Fail), 2 config/auth/API/usage errors (Config),
// 4 refused by a server cooldown or rate limit, retry later (RateLimited).
// Code 3 is retired: it meant "completed without run correlation" until
// run-now returned a run id.
package clierr

import (
	"fmt"
	"time"
)

type failErr struct{ msg string }

func (e failErr) Error() string { return e.msg }

type rateLimitedErr struct {
	msg        string
	retryAfter time.Duration
}

func (e rateLimitedErr) Error() string { return e.msg }

// Fail marks an assertion/check failure -> exit code 1.
func Fail(format string, a ...any) error { return failErr{fmt.Sprintf(format, a...)} }

// Config marks a config/auth/API/usage error -> exit code 2.
func Config(format string, a ...any) error { return fmt.Errorf(format, a...) }

// RateLimited marks a request the API refused with HTTP 429 (a cooldown or a
// rate limit) -> exit code 4. retryAfter is the server's Retry-After (zero if
// none).
func RateLimited(retryAfter time.Duration, format string, a ...any) error {
	return rateLimitedErr{msg: fmt.Sprintf(format, a...), retryAfter: retryAfter}
}

// RetryAfter returns the wait carried by a RateLimited error.
func RetryAfter(err error) (time.Duration, bool) {
	if e, ok := err.(rateLimitedErr); ok {
		return e.retryAfter, true
	}
	return 0, false
}

// Code maps an error to the CLI exit contract: 0 ok, 1 assertion failed,
// 4 rate limited, 2 everything else.
func Code(err error) int {
	if err == nil {
		return 0
	}
	if _, ok := err.(failErr); ok {
		return 1
	}
	if _, ok := err.(rateLimitedErr); ok {
		return 4
	}
	return 2
}
