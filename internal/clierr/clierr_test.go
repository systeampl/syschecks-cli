package clierr

import (
	"testing"
	"time"
)

func TestCode(t *testing.T) {
	if Code(nil) != 0 {
		t.Error("nil → 0")
	}
	if Code(Fail("down")) != 1 {
		t.Error("Fail → 1")
	}
	if Code(Config("bad")) != 2 {
		t.Error("Config → 2")
	}
	if Code(errPlain{}) != 2 {
		t.Error("plain error -> 2")
	}
	if Code(RateLimited(17*time.Second, "cooling down")) != 4 {
		t.Error("RateLimited -> 4")
	}
}

func TestRetryAfter(t *testing.T) {
	if d, ok := RetryAfter(RateLimited(17*time.Second, "x")); !ok || d != 17*time.Second {
		t.Errorf("RetryAfter(RateLimited) = %v, %v", d, ok)
	}
	if _, ok := RetryAfter(Config("x")); ok {
		t.Error("RetryAfter(Config) must be false")
	}
}

type errPlain struct{}

func (errPlain) Error() string { return "x" }
