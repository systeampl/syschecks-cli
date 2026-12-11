package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestCheckRunWaitDownReturnsExitCode1 is the load-bearing CI contract for
// this task: `check run <id> --wait` must exit 1 when the check settles DOWN.
func TestCheckRunWaitDownReturnsExitCode1(t *testing.T) {
	prev := checkSettlePollInterval
	checkSettlePollInterval = 10 * time.Millisecond
	t.Cleanup(func() { checkSettlePollInterval = prev })

	api := newFakeAPI(t)
	var triggered bool
	api.OnRequest("POST", "/api/checks/5/run-now", func(*http.Request) (int, any) {
		triggered = true
		return 200, map[string]any{"queued": true}
	})
	api.OnRequest("GET", "/api/checks/5", func(*http.Request) (int, any) {
		if !triggered {
			return 200, map[string]any{
				"id": 5, "name": "x", "status": "UP", "last_ping": "2026-01-01T00:00:00Z",
				"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
			}
		}
		return 200, map[string]any{
			"id": 5, "name": "x", "status": "DOWN", "last_ping": "2026-01-01T00:00:05Z",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:05Z", "uuid": "u",
		}
	})

	err := runCLIErr(t, "check", "run", "5", "--wait", "--timeout", "2s")
	if got := exitCode(err); got != 1 {
		t.Fatalf("exit code = %d, want 1 (assertion failed): err=%v", got, err)
	}
}

func TestCheckRunWaitUpSucceeds(t *testing.T) {
	prev := checkSettlePollInterval
	checkSettlePollInterval = 10 * time.Millisecond
	t.Cleanup(func() { checkSettlePollInterval = prev })

	api := newFakeAPI(t)
	var triggered bool
	api.OnRequest("POST", "/api/checks/7/run-now", func(*http.Request) (int, any) {
		triggered = true
		return 200, map[string]any{"queued": true}
	})
	api.OnRequest("GET", "/api/checks/7", func(*http.Request) (int, any) {
		lp := "2026-01-01T00:00:00Z"
		if triggered {
			lp = "2026-01-01T00:00:05Z"
		}
		return 200, map[string]any{
			"id": 7, "name": "y", "status": "UP", "last_ping": lp,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": lp, "uuid": "u",
		}
	})

	out := runCLIOut(t, "check", "run", "7", "--wait", "--timeout", "2s")
	if !strings.Contains(out, "UP") {
		t.Fatalf("check run --wait output = %q", out)
	}
}

func TestCheckRunWaitWaitsPastStaleResultAndTimesOut(t *testing.T) {
	prev := checkSettlePollInterval
	checkSettlePollInterval = 10 * time.Millisecond
	t.Cleanup(func() { checkSettlePollInterval = prev })

	api := newFakeAPI(t)
	api.On("POST", "/api/checks/8/run-now", 200, map[string]any{"queued": true})
	api.On("GET", "/api/checks/8", 200, map[string]any{
		"id": 8, "name": "stale", "status": "UP", "last_ping": "2026-01-01T00:00:00Z",
		"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
	})

	err := runCLIErr(t, "check", "run", "8", "--wait", "--timeout", "50ms")
	if got := exitCode(err); got != 2 {
		t.Fatalf("stale check run --wait exit code = %d, want 2 (timeout): err=%v", got, err)
	}
}

func TestCheckRunWaitCorrelatesRunIDAcrossInterleavedProbe(t *testing.T) {
	prev := checkSettlePollInterval
	checkSettlePollInterval = 10 * time.Millisecond
	t.Cleanup(func() { checkSettlePollInterval = prev })

	api := newFakeAPI(t)
	var polls int
	api.On("POST", "/api/checks/11/run-now", 200, map[string]any{"queued": true, "run_id": "run-ours"})
	api.OnRequest("GET", "/api/checks/11", func(*http.Request) (int, any) {
		polls++
		switch polls {
		case 1: // baseline before trigger
			return 200, map[string]any{
				"id": 11, "name": "api", "status": "UP", "last_ping": "2026-01-01T00:00:00Z",
				"current_run_id": "run-old", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
			}
		case 2: // overlapping scheduled probe finishes with newer last_ping but wrong run_id
			return 200, map[string]any{
				"id": 11, "name": "api", "status": "UP", "last_ping": "2026-01-01T00:00:03Z",
				"current_run_id": "run-scheduled", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:03Z", "uuid": "u",
			}
		default: // our correlated run finishes DOWN
			return 200, map[string]any{
				"id": 11, "name": "api", "status": "DOWN", "last_ping": "2026-01-01T00:00:05Z",
				"current_run_id": "run-ours", "created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:05Z", "uuid": "u",
			}
		}
	})

	stdout, stderr, code := runCLISeparate(t, "check", "run", "11", "--wait", "--timeout", "2s")
	if code != 1 {
		t.Fatalf("correlated interleaved run: code=%d, want 1 (stdout=%q stderr=%q)", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "check 11 is DOWN") {
		t.Fatalf("expected DOWN status on stdout, got %q", stdout)
	}
	if strings.Contains(stderr, "did not return a run_id") {
		t.Fatalf("unexpected uncorrelated notice when run_id was returned: %q", stderr)
	}
	if polls < 3 {
		t.Fatalf("expected at least 3 GET polls (baseline + ignored scheduled + ours), got %d", polls)
	}
}

func TestCheckRunWaitRejectsProbeStartedBeforeQueuedAtAndWarnsWithoutRunID(t *testing.T) {
	prev := checkSettlePollInterval
	checkSettlePollInterval = 10 * time.Millisecond
	t.Cleanup(func() { checkSettlePollInterval = prev })

	api := newFakeAPI(t)
	var polls int
	api.On("POST", "/api/checks/12/run-now", 200, map[string]any{
		"queued": true, "queued_at": "2026-01-01T00:00:04Z",
	})
	api.OnRequest("GET", "/api/checks/12", func(*http.Request) (int, any) {
		polls++
		switch polls {
		case 1:
			return 200, map[string]any{
				"id": 12, "name": "api", "status": "UP", "last_ping": "2026-01-01T00:00:00Z",
				"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
			}
		case 2: // finished at :05 but took 3000ms -> started at :02 (< queued_at :04), must ignore
			return 200, map[string]any{
				"id": 12, "name": "api", "status": "UP", "last_ping": "2026-01-01T00:00:05Z", "last_duration": 3000,
				"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:05Z", "uuid": "u",
			}
		default: // finished at :06, took 500ms -> started at :05.5 (>= queued_at :04)
			return 200, map[string]any{
				"id": 12, "name": "api", "status": "UP", "last_ping": "2026-01-01T00:00:06Z", "last_duration": 500,
				"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:06Z", "uuid": "u",
			}
		}
	})

	stdout, stderr, code := runCLISeparate(t, "check", "run", "12", "--wait", "--timeout", "2s")
	if code != 0 || !strings.Contains(stdout, "check 12 is UP") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "did not return a run_id") {
		t.Fatalf("expected uncorrelated notice on stderr, got %q", stderr)
	}
	if polls < 3 {
		t.Fatalf("expected pre-queued overlapping probe to be skipped, polls=%d", polls)
	}
}

func TestCheckRunWaitNilLastPingCompletesOnUpdatedAtChange(t *testing.T) {
	prev := checkSettlePollInterval
	checkSettlePollInterval = 10 * time.Millisecond
	t.Cleanup(func() { checkSettlePollInterval = prev })

	api := newFakeAPI(t)
	var triggered bool
	api.OnRequest("POST", "/api/checks/13/run-now", func(*http.Request) (int, any) {
		triggered = true
		return 200, map[string]any{"queued": true}
	})
	api.OnRequest("GET", "/api/checks/13", func(*http.Request) (int, any) {
		upd := "2026-01-01T00:00:00Z"
		if triggered {
			upd = "2026-01-01T00:00:05Z"
		}
		return 200, map[string]any{
			"id": 13, "name": "nil-ping", "status": "UP",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": upd, "uuid": "u",
		}
	})

	stdout, _, code := runCLISeparate(t, "check", "run", "13", "--wait", "--timeout", "2s")
	if code != 0 || !strings.Contains(stdout, "check 13 is UP") {
		t.Fatalf("nil last_ping wait: code=%d stdout=%q", code, stdout)
	}
}

func TestCheckRunWaitTimeoutBoundsHTTPRequest(t *testing.T) {
	prev := checkSettlePollInterval
	checkSettlePollInterval = 10 * time.Millisecond
	t.Cleanup(func() { checkSettlePollInterval = prev })

	api := newFakeAPI(t)
	api.OnRequest("GET", "/api/checks/14", func(r *http.Request) (int, any) {
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
		return 200, map[string]any{}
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

func TestCheckUpdateAndDeleteByName(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/checks/", 200, []map[string]any{
		{"id": 4, "name": "web", "type": "http", "status": "UP"},
	})
	api.On("PUT", "/api/checks/4", 200, map[string]any{
		"id": 4, "name": "web", "status": "UP",
		"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
	})
	var deleted bool
	api.OnRequest("DELETE", "/api/checks/4", func(*http.Request) (int, any) {
		deleted = true
		return 200, map[string]any{}
	})

	out := runCLIOut(t, "check", "update", "web", "--interval", "30")
	if !strings.Contains(out, "4") {
		t.Fatalf("check update by name output = %q", out)
	}
	out = runCLIOut(t, "check", "rm", "web", "-y")
	if !deleted || !strings.Contains(out, "4") {
		t.Fatalf("check rm by name: deleted=%v out=%q", deleted, out)
	}
}

func TestCheckRunNoWaitTriggersOnly(t *testing.T) {
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/9/run-now", 200, map[string]any{})

	out := runCLIOut(t, "check", "run", "9")
	if !strings.Contains(out, "9") {
		t.Fatalf("check run output = %q", out)
	}
}

func TestCheckList(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/checks/", 200, []map[string]any{
		{"id": 1, "name": "web", "type": "http", "status": "UP"},
		{"id": 2, "name": "db", "type": "tcp", "status": "DOWN"},
	})

	out := runCLIOut(t, "check", "list")
	if !strings.Contains(out, "web") || !strings.Contains(out, "db") {
		t.Fatalf("check list output = %q", out)
	}
}

func TestCheckGetByID(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/checks/3", 200, map[string]any{
		"id": 3, "name": "web", "type": "http", "status": "UP", "url": "https://example.com",
		"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
	})

	out := runCLIOut(t, "check", "get", "3")
	if !strings.Contains(out, "web") || !strings.Contains(out, "https://example.com") {
		t.Fatalf("check get output = %q", out)
	}
}

func TestCheckGetByName(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/checks/", 200, []map[string]any{
		{"id": 1, "name": "web", "type": "http", "status": "UP"},
		{"id": 2, "name": "db", "type": "tcp", "status": "DOWN"},
	})
	api.On("GET", "/api/checks/1", 200, map[string]any{
		"id": 1, "name": "web", "type": "http", "status": "UP", "url": "https://example.com",
		"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
	})

	out := runCLIOut(t, "check", "get", "web")
	if !strings.Contains(out, "https://example.com") {
		t.Fatalf("check get by name output = %q", out)
	}
}

func TestCheckGetByNameAmbiguous(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/checks/", 200, []map[string]any{
		{"id": 1, "name": "web", "type": "http", "status": "UP"},
		{"id": 2, "name": "web", "type": "tcp", "status": "DOWN"},
	})

	err := runCLIErr(t, "check", "get", "web")
	if exitCode(err) != 2 {
		t.Fatalf("want exit code 2 for ambiguous name, got %d (err=%v)", exitCode(err), err)
	}
}

func TestCheckGetByNameNotFound(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/checks/", 200, []map[string]any{})

	err := runCLIErr(t, "check", "get", "nope")
	if exitCode(err) != 2 {
		t.Fatalf("want exit code 2 for not-found name, got %d (err=%v)", exitCode(err), err)
	}
}

func TestCheckPause(t *testing.T) {
	api := newFakeAPI(t)
	api.On("PUT", "/api/checks/4", 200, map[string]any{
		"id": 4, "name": "web", "status": "PAUSED",
		"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
	})

	out := runCLIOut(t, "check", "pause", "4")
	if !strings.Contains(out, "4") {
		t.Fatalf("check pause output = %q", out)
	}
}

func TestCheckResume(t *testing.T) {
	api := newFakeAPI(t)
	api.On("PUT", "/api/checks/4", 200, map[string]any{
		"id": 4, "name": "web", "status": "UP",
		"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
	})

	out := runCLIOut(t, "check", "resume", "4")
	if !strings.Contains(out, "4") {
		t.Fatalf("check resume output = %q", out)
	}
}

func TestCheckTestAlert(t *testing.T) {
	api := newFakeAPI(t)
	api.On("POST", "/api/checks/4/test-alert", 200, map[string]any{})

	out := runCLIOut(t, "check", "test-alert", "4")
	if !strings.Contains(out, "4") {
		t.Fatalf("check test-alert output = %q", out)
	}
}

// TestCheckCreatePostsCheckCreateBody drives `check create` end-to-end
// through the registry: the flags must land in a JSON body shaped like
// models.CheckCreate (snake_case keys) POSTed to /api/checks/, and the
// rendered output must reflect the API's response.
func TestCheckCreatePostsCheckCreateBody(t *testing.T) {
	api := newFakeAPI(t)
	var gotBody map[string]any
	api.OnRequest("POST", "/api/checks/", func(r *http.Request) (int, any) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding check create request body: %v", err)
		}
		return 200, map[string]any{
			"id": 42, "name": "web", "status": "UP",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
		}
	})

	out := runCLIOut(t, "check", "create", "--name", "web", "--project-id", "7", "--url", "https://example.com", "--interval", "60")

	if gotBody["name"] != "web" {
		t.Fatalf("check create body name = %v, want web (body=%#v)", gotBody["name"], gotBody)
	}
	if gotBody["project_id"] != float64(7) {
		t.Fatalf("check create body project_id = %v, want 7 (body=%#v)", gotBody["project_id"], gotBody)
	}
	if gotBody["url"] != "https://example.com" {
		t.Fatalf("check create body url = %v, want https://example.com (body=%#v)", gotBody["url"], gotBody)
	}
	if gotBody["interval"] != float64(60) {
		t.Fatalf("check create body interval = %v, want 60 (body=%#v)", gotBody["interval"], gotBody)
	}
	if !strings.Contains(out, "42") || !strings.Contains(out, "web") {
		t.Fatalf("check create output = %q", out)
	}
}

// TestCheckCreateRequiresNameAndProjectID checks that CheckCreate's two
// required fields (name, project_id) are enforced before the SDK is ever
// called: create with neither is a clierr.Config error (exit code 2).
func TestCheckCreateRequiresNameAndProjectID(t *testing.T) {
	newFakeAPI(t)
	err := runCLIErr(t, "check", "create", "--url", "https://example.com")
	if exitCode(err) != 2 {
		t.Fatalf("check create with no --name/--project-id: exit code = %d, want 2 (err=%v)", exitCode(err), err)
	}
}

// TestCheckUpdatePutsBody drives `check update <id>` through the registry:
// the changed flag must land in a PUT to /api/checks/{id}.
func TestCheckUpdatePutsBody(t *testing.T) {
	api := newFakeAPI(t)
	var gotBody map[string]any
	api.OnRequest("PUT", "/api/checks/4", func(r *http.Request) (int, any) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding check update request body: %v", err)
		}
		return 200, map[string]any{
			"id": 4, "name": "web", "status": "UP",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
		}
	})

	out := runCLIOut(t, "check", "update", "4", "--interval", "30")

	if gotBody["interval"] != float64(30) {
		t.Fatalf("check update body interval = %v, want 30 (body=%#v)", gotBody["interval"], gotBody)
	}
	if _, ok := gotBody["name"]; ok {
		t.Fatalf("check update body must not carry unset fields: %#v", gotBody)
	}
	if !strings.Contains(out, "4") {
		t.Fatalf("check update output = %q", out)
	}
}

// TestCheckDelete drives `check delete <id>` through the registry: it must
// DELETE /api/checks/{id} and report the deleted id.
func TestCheckDelete(t *testing.T) {
	api := newFakeAPI(t)
	var called bool
	api.OnRequest("DELETE", "/api/checks/4", func(*http.Request) (int, any) {
		called = true
		return 200, map[string]any{}
	})

	out := runCLIOut(t, "check", "delete", "4", "--yes")

	if !called {
		t.Fatal("check delete did not call DELETE /api/checks/4")
	}
	if !strings.Contains(out, "4") {
		t.Fatalf("check delete output = %q", out)
	}
}

// TestCheckCreateSendsSelectorContentMatchFields guards the failure mode that
// forced v0.3.1 off the release page: `check create` marshals through the SDK
// model, so a field the SDK does not know is dropped between the flag and the
// wire with no error anywhere.
func TestCheckCreateSendsSelectorContentMatchFields(t *testing.T) {
	api := newFakeAPI(t)
	var gotBody map[string]any
	api.OnRequest("POST", "/api/checks/", func(r *http.Request) (int, any) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding create POST body: %v", err)
		}
		return 200, map[string]any{
			"id": 5, "name": "canonical", "type": "uptime", "status": "UP",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
		}
	})

	if _, err := runCLI(t, "", "check", "create",
		"--project-id", "1", "--name", "canonical", "--type", "uptime",
		"--url", "https://example.com",
		"--content-match-enabled",
		"--content-match-selector", "link[rel=canonical]",
		"--content-match-extract", "attribute",
		"--content-match-attribute", "href",
		"--content-match-type", "equals",
		"--content-match-text", "https://example.com/",
	); err != nil {
		t.Fatalf("check create: %v", err)
	}

	if gotBody == nil {
		t.Fatal("check create never POSTed /api/checks/")
	}
	for field, want := range map[string]string{
		"content_match_selector":  "link[rel=canonical]",
		"content_match_extract":   "attribute",
		"content_match_attribute": "href",
		"content_match_type":      "equals",
	} {
		if gotBody[field] != want {
			t.Errorf("create body %s = %v, want %q (body=%#v)", field, gotBody[field], want, gotBody)
		}
	}
}

// TestCheckUpdateSendsEmptyStringToClearContentMatchText pins the clearing
// half of the contract. The API clears a text field on "" and reads null as
// "no change", so an explicitly-empty flag must survive to the wire as "";
// dropping it (or sending null) would make the field unclearable from the CLI,
// which is exactly the bug the web UI had.
func TestCheckUpdateSendsEmptyStringToClearContentMatchText(t *testing.T) {
	api := newFakeAPI(t)
	var gotBody map[string]any
	api.OnRequest("PUT", "/api/checks/4", func(r *http.Request) (int, any) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding update body: %v", err)
		}
		return 200, map[string]any{
			"id": 4, "name": "x", "type": "uptime", "status": "UP",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
		}
	})

	if _, err := runCLI(t, "", "check", "update", "4", "--content-match-text", ""); err != nil {
		t.Fatalf("check update: %v", err)
	}
	v, present := gotBody["content_match_text"]
	if !present {
		t.Fatalf("content_match_text missing from update body — the field can never be cleared (body=%#v)", gotBody)
	}
	if v != "" {
		t.Errorf("content_match_text = %#v, want \"\"", v)
	}
}
