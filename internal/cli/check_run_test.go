package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

const testRunID = "0b6f2a3e-7d1c-4c8e-9a51-2f4d1e0c9b77"

func fastRunPoll(t *testing.T) {
	t.Helper()
	prev := checkRunPollInterval
	checkRunPollInterval = 10 * time.Millisecond
	t.Cleanup(func() { checkRunPollInterval = prev })
}

func queuedRun(checkID int, locations any) map[string]any {
	return map[string]any{
		"queued": true, "check_id": checkID, "check_type": "uptime", "run_id": testRunID, "status": "queued",
		"requested_at": "2026-12-21T10:00:00Z", "deadline_at": "2026-12-21T10:03:00Z", "locations": locations,
	}
}

func runState(checkID int, status string, extra map[string]any) map[string]any {
	m := map[string]any{
		"run_id": testRunID, "check_id": checkID, "status": status,
		"requested_at": "2026-12-21T10:00:00Z", "deadline_at": "2026-12-21T10:03:00Z",
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// scriptedRuns serves the given GET /runs/{id} states in order (the last one
// repeats).
func scriptedRuns(api *fakeAPI, checkID string, states ...map[string]any) *int {
	polls := 0
	api.OnRequest("GET", "/api/checks/"+checkID+"/runs/"+testRunID, func(*http.Request) (int, any) {
		s := states[min(polls, len(states)-1)]
		polls++
		return 200, s
	})
	return &polls
}

func TestCheckRunNoWaitPrintsTheQueuedRun(t *testing.T) {
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/9/run-now", 200, queuedRun(9, 5))

	out := runCLIOut(t, "check", "run", "9")
	for _, want := range []string{testRunID, "queued", "5"} {
		if !strings.Contains(out, want) {
			t.Fatalf("check run output %q lacks %q", out, want)
		}
	}
}

func TestChecksRunNowAliasAndJSONOutput(t *testing.T) {
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/9/run-now", 200, queuedRun(9, nil))

	out := runCLIOut(t, "checks", "run-now", "9", "-o", "json")
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("-o json output is not one JSON object: %v\n%s", err, out)
	}
	if got["run_id"] != testRunID || got["status"] != "queued" || got["locations"] != nil {
		t.Fatalf("json = %#v", got)
	}
}

func TestCheckRunQuietPrintsRunID(t *testing.T) {
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/9/run-now", 200, queuedRun(9, nil))

	out := runCLIOut(t, "check", "run", "9", "-q")
	if strings.TrimSpace(out) != testRunID {
		t.Fatalf("-q output = %q, want the run id", out)
	}
}

func TestCheckRunWaitUpExitsZero(t *testing.T) {
	fastRunPoll(t)
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/5/run-now", 200, queuedRun(5, nil))
	polls := scriptedRuns(api, "5",
		runState(5, "queued", nil),
		runState(5, "running", nil),
		runState(5, "succeeded", map[string]any{"result": map[string]any{"status": "up", "response_time_ms": 120}}),
	)

	stdout, stderr, code := runCLISeparate(t, "check", "run", "5", "--wait", "--timeout", "5s")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0: stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "UP") || !strings.Contains(stdout, "120") || !strings.Contains(stdout, "succeeded") {
		t.Fatalf("stdout = %q", stdout)
	}
	if *polls != 3 {
		t.Fatalf("polls = %d, want 3", *polls)
	}
}

func TestCheckRunWaitDownExitsOne(t *testing.T) {
	fastRunPoll(t)
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/5/run-now", 200, queuedRun(5, 3))
	scriptedRuns(api, "5", runState(5, "succeeded", map[string]any{
		"result": map[string]any{"status": "down", "message": "HTTP 503"},
	}))

	stdout, stderr, code := runCLISeparate(t, "check", "run", "5", "--wait")
	if code != 1 {
		t.Fatalf("exit code = %d, want 1: stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "DOWN") || !strings.Contains(stdout, "HTTP 503") {
		t.Fatalf("stdout = %q", stdout)
	}
	if !strings.Contains(stderr, "check 5 is DOWN") || !strings.Contains(stderr, "3 locations") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestCheckRunWaitServerTimeoutExitsTwo(t *testing.T) {
	fastRunPoll(t)
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/5/run-now", 200, queuedRun(5, 4))
	msg := "No monitoring location reported a result within 3 minutes. The check still runs on its next regular cycle."
	scriptedRuns(api, "5", runState(5, "timeout", map[string]any{"error": msg}))

	_, stderr, code := runCLISeparate(t, "check", "run", "5", "--wait")
	if code != 2 || !strings.Contains(stderr, msg) {
		t.Fatalf("code = %d, stderr = %q; want 2 and the server's error", code, stderr)
	}
}

func TestCheckRunWaitClientTimeoutExitsTwo(t *testing.T) {
	fastRunPoll(t)
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/5/run-now", 200, queuedRun(5, nil))
	scriptedRuns(api, "5", runState(5, "running", nil))

	_, stderr, code := runCLISeparate(t, "check", "run", "5", "--wait", "--timeout", "100ms")
	if code != 2 || !strings.Contains(stderr, "no result within") || !strings.Contains(stderr, "running") {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
}

func TestCheckRunWaitTimeoutBoundsHTTPRequest(t *testing.T) {
	api := newFakeAPI(t)
	api.OnRequest("POST", "/api/checks/14/run-now", func(r *http.Request) (int, any) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
		return 200, queuedRun(14, nil)
	})

	start := time.Now()
	_, _, code := runCLISeparate(t, "check", "run", "14", "--wait", "--timeout", "100ms")
	if code != 2 {
		t.Fatalf("slow HTTP timeout code = %d, want 2", code)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("--timeout did not bound HTTP call: elapsed=%v", elapsed)
	}
}

func TestCheckRun429ExitsFourWithRetryAfter(t *testing.T) {
	api := newFakeAPI(t)
	detail := "This check runs on its monitoring locations at most once every 60 seconds on demand, and not while a previous run is pending. Try again in 17 seconds."
	api.On("POST", "/api/checks/5/run-now", 429, withHeaders{
		headers: map[string]string{"Retry-After": "17"},
		body:    map[string]any{"detail": detail},
	})

	stdout, stderr, code := runCLISeparate(t, "check", "run", "5", "--wait")
	if code != 4 {
		t.Fatalf("exit code = %d, want 4: stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "try again in 17 s") || !strings.Contains(stderr, detail) {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestCheckRun429JSONErrorCarriesRetryAfter(t *testing.T) {
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/5/run-now", 429, map[string]any{
		"error": "rate_limit_exceeded", "detail": "Rate limit exceeded: 5 per 1 minute", "retry_after": 42,
	})

	_, stderr, code := runCLISeparate(t, "check", "run", "5", "-o", "json")
	if code != 4 {
		t.Fatalf("exit code = %d, want 4 (stderr=%q)", code, stderr)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(stderr)), &got); err != nil {
		t.Fatalf("stderr is not a JSON object: %v: %q", err, stderr)
	}
	if got["retry_after"] != float64(42) || !strings.Contains(got["error"].(string), "try again in 42 s") {
		t.Fatalf("json error = %#v", got)
	}
}

func TestCheckRunHeartbeat400ExitsTwo(t *testing.T) {
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/5/run-now", 400, map[string]any{"detail": "Heartbeat checks cannot be run manually"})

	_, stderr, code := runCLISeparate(t, "check", "run", "5")
	if code != 2 || !strings.Contains(stderr, "Heartbeat checks cannot be run manually") {
		t.Fatalf("code = %d, stderr = %q", code, stderr)
	}
}
