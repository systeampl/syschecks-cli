// Package clierr defines the CLI's typed exit-code contract: 0 success,
// 1 assertion/check failure (Fail), 2 config/auth/API/usage errors (Config),
// 3 completed without run correlation (Uncorrelated).
package clierr

import "fmt"

type failErr struct{ msg string }

func (e failErr) Error() string { return e.msg }

type uncorrelatedErr struct{ msg string }

func (e uncorrelatedErr) Error() string { return e.msg }

// Fail marks an assertion/check failure -> exit code 1.
func Fail(format string, a ...any) error { return failErr{fmt.Sprintf(format, a...)} }

// Config marks a config/auth/API/usage error -> exit code 2.
func Config(format string, a ...any) error { return fmt.Errorf(format, a...) }

// Uncorrelated marks a completed wait whose observed result cannot be
// correlated to the specific run triggered by this invocation -> exit code 3.
func Uncorrelated(format string, a ...any) error { return uncorrelatedErr{fmt.Sprintf(format, a...)} }

// Code maps an error to the CLI exit contract: 0 ok, 1 assertion failed,
// 3 completed but uncorrelated, 2 everything else.
func Code(err error) int {
	if err == nil {
		return 0
	}
	if _, ok := err.(failErr); ok {
		return 1
	}
	if _, ok := err.(uncorrelatedErr); ok {
		return 3
	}
	return 2
}
