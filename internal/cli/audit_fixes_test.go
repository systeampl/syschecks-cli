package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResultOutputsGoToStdoutNotStderr(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/profile/", 200, map[string]any{
		"id": 1, "email": "dev@example.com", "full_name": "Dev", "is_active": true,
		"created_at": "2026-01-01T00:00:00Z",
	})

	// version
	stdout, stderr, code := runCLISeparate(t, "version")
	if code != 0 || !strings.Contains(stdout, "syschecks") || stderr != "" {
		t.Fatalf("version: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// --version flag on root
	stdout, stderr, code = runCLISeparate(t, "--version")
	if code != 0 || !strings.Contains(stdout, "syschecks") || stderr != "" {
		t.Fatalf("--version: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// auth whoami
	stdout, stderr, code = runCLISeparate(t, "auth", "whoami")
	if code != 0 || !strings.Contains(stdout, "dev@example.com") || stderr != "" {
		t.Fatalf("auth whoami: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// auth whoami -o json
	stdout, stderr, code = runCLISeparate(t, "auth", "whoami", "-o", "json")
	if code != 0 || !strings.Contains(stdout, `"email": "dev@example.com"`) || stderr != "" {
		t.Fatalf("auth whoami -o json: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// config set-context / use-context / current-context
	stdout, stderr, code = runCLISeparate(t, "config", "set-context", "dev", "--api-url", api.URL, "--org", "acme")
	if code != 0 || !strings.Contains(stdout, "dev") || stderr != "" {
		t.Fatalf("config set-context: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	stdout, stderr, code = runCLISeparate(t, "config", "use-context", "dev")
	if code != 0 || !strings.Contains(stdout, "dev") || stderr != "" {
		t.Fatalf("config use-context: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	stdout, stderr, code = runCLISeparate(t, "config", "current-context")
	if code != 0 || strings.TrimSpace(stdout) != "dev" || stderr != "" {
		t.Fatalf("config current-context: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// clearing org via --org ""
	stdout, stderr, code = runCLISeparate(t, "config", "set-context", "dev", "--org", "")
	if code != 0 || stderr != "" {
		t.Fatalf("config set-context --org '': code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	stdout, _, code = runCLISeparate(t, "config", "get-contexts", "-o", "json")
	if code != 0 || strings.Contains(stdout, `"acme"`) {
		t.Fatalf("expected org cleared in context, got: %s", stdout)
	}
}

func TestGlobalValidationRejectsUnknownOutputAndExtraArgs(t *testing.T) {
	newFakeAPI(t)

	_, stderr, code := runCLISeparate(t, "version", "-o", "bogus")
	if code != 2 || !strings.Contains(stderr, "unknown output format") {
		t.Fatalf("version -o bogus: code=%d stderr=%q", code, stderr)
	}

	_, stderr, code = runCLISeparate(t, "version", "extra")
	if code != 2 || stderr == "" {
		t.Fatalf("version extra: code=%d stderr=%q", code, stderr)
	}

	_, stderr, code = runCLISeparate(t, "check", "list", "extra")
	if code != 2 || stderr == "" {
		t.Fatalf("check list extra: code=%d stderr=%q", code, stderr)
	}
}

func TestTokenPrecedenceNoteDoesNotLeakSecrets(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/profile/", 200, map[string]any{
		"id": 1, "email": "dev@example.com", "is_active": true, "created_at": "2026-01-01T00:00:00Z",
	})
	t.Setenv("SYSCHECKS_TOKEN", "pat_env_secret_123456")

	stdout, stderr, code := runCLISeparate(t, "--token", "pat_flag_secret_654321", "auth", "whoami")
	if code != 0 || !strings.Contains(stdout, "dev@example.com") {
		t.Fatalf("auth whoami with both tokens: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "SYSCHECKS_TOKEN") {
		t.Fatalf("expected stderr note about SYSCHECKS_TOKEN precedence, got %q", stderr)
	}
	if strings.Contains(stderr, "pat_env_secret") || strings.Contains(stderr, "pat_flag_secret") {
		t.Fatalf("stderr leaked token value: %q", stderr)
	}
}

func TestVerifyPositionalURLAndJSONOutput(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(200)
	}))
	defer srv.Close()

	stdout, stderr, code := runCLISeparate(t, "verify", srv.URL)
	if code != 0 || !strings.Contains(stdout, "OK:") || stderr != "" {
		t.Fatalf("verify positional: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	stdout, stderr, code = runCLISeparate(t, "verify", srv.URL, "-o", "json")
	if code != 0 || !strings.Contains(stdout, `"ok": true`) || stderr != "" {
		t.Fatalf("verify -o json: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	_, _, code = runCLISeparate(t, "verify", srv.URL, "--url", srv.URL)
	if code != 2 {
		t.Fatalf("verify both positional and --url: code=%d, want 2", code)
	}
}

func TestIncidentListIncludesCheckIDAndCaseInsensitiveStatus(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/incidents", 200, map[string]any{
		"incidents": []map[string]any{
			{"start_log_id": 77, "check_id": 392, "check_name": "web", "max_status": "DOWN", "started_at": "2026-01-01T00:00:00Z"},
			{"start_log_id": 78, "check_id": 393, "check_name": "api", "max_status": "DEGRADED", "started_at": "2026-01-01T00:01:00Z"},
		},
	})

	out := runCLIOut(t, "incident", "list", "--status", "down", "-o", "json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("decoding incident list json: %v\n%s", err, out)
	}
	if len(rows) != 1 || rows[0]["check_id"] != float64(392) {
		t.Fatalf("incident list rows = %#v, want 1 row with check_id=392", rows)
	}
}

func TestStatusPageListAndMaintenanceCreateOrgScope(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/status-pages/", 200, []map[string]any{})
	api.On("GET", "/api/status-pages/20", 200, map[string]any{
		"id": 20, "name": "Status", "slug": "status", "is_active": true, "is_public": true,
		"created_at": "2026-01-01T00:00:00Z",
	})
	var mwBody map[string]any
	api.OnRequest("POST", "/api/maintenance/", func(r *http.Request) (int, any) {
		_ = json.NewDecoder(r.Body).Decode(&mwBody)
		return 200, map[string]any{
			"id": 10, "name": "upgrade", "start_time": "2026-01-01T00:00:00Z", "end_time": "2026-01-01T01:00:00Z",
			"is_active": true, "is_recurring": false,
		}
	})

	runCLIOut(t, "status-page", "list", "--org", "42")
	if got := api.query("GET", "/api/status-pages/").Get("organization_id"); got != "42" {
		t.Fatalf("status-page list sent organization_id=%q, want 42", got)
	}

	// status-page get must not fail when context carries a stale org slug
	runCLIOut(t, "config", "set-context", "stale", "--api-url", api.URL, "--org", "stale-org-slug")
	runCLIOut(t, "config", "use-context", "stale")
	out := runCLIOut(t, "status-page", "get", "20")
	if !strings.Contains(out, "status") {
		t.Fatalf("status-page get with stale context org = %q", out)
	}

	// status-page create with explicit --org now resolves and sends organization_id (unlocked by syschecks-go v0.6.x)
	var spBody map[string]any
	api.OnRequest("POST", "/api/status-pages/", func(r *http.Request) (int, any) {
		_ = json.NewDecoder(r.Body).Decode(&spBody)
		return 200, map[string]any{
			"id": 21, "name": "S", "slug": "s", "organization_id": 42, "is_active": true, "is_public": true,
			"theme": "dark", "accent_color": "#2563eb", "created_at": "2026-01-01T00:00:00Z",
		}
	})
	runCLIOut(t, "status-page", "create", "--org", "42", "--name", "S", "--slug", "s", "--theme", "dark", "--accent-color", "#2563eb")
	if spBody == nil || spBody["organization_id"] != float64(42) || spBody["theme"] != "dark" || spBody["accent_color"] != "#2563eb" {
		t.Fatalf("status-page create body = %#v, want organization_id=42, theme=dark, accent_color=#2563eb", spBody)
	}

	runCLIOut(t, "maintenance-window", "create", "--org", "42", "--name", "upgrade", "--start-time", "2026-01-01T00:00:00Z", "--end-time", "2026-01-01T01:00:00Z", "--show-on-status-page")
	if mwBody == nil || mwBody["organization_id"] != float64(42) || mwBody["show_on_status_page"] != true {
		t.Fatalf("maintenance-window create body = %#v, want organization_id=42 and show_on_status_page=true", mwBody)
	}
}

func TestPlaybookUpdateRetainsTriggerTypeFlag(t *testing.T) {
	api := newFakeAPI(t)
	var gotBody map[string]any
	api.OnRequest("PUT", "/api/organizations/1/playbooks/3", func(r *http.Request) (int, any) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		return 200, map[string]any{
			"id": 3, "name": "pb", "trigger_type": "check_down", "is_active": true,
			"organization_id": 1, "created_at": "2026-01-01T00:00:00Z",
		}
	})

	runCLIOut(t, "--org", "1", "playbook", "update", "3", "--trigger-type", "check_down")
	if gotBody == nil || gotBody["trigger_type"] != "check_down" {
		t.Fatalf("playbook update body = %#v, want trigger_type=check_down", gotBody)
	}
}

func TestUpdateSpecificFlagsContactMethodAndProject(t *testing.T) {
	api := newFakeAPI(t)
	var cmBody, projBody map[string]any
	api.OnRequest("PATCH", "/api/profile/contact-methods/5", func(r *http.Request) (int, any) {
		_ = json.NewDecoder(r.Body).Decode(&cmBody)
		return 200, map[string]any{
			"id": 5, "kind": "email", "label": "work", "value": "a@b.c", "enabled": false, "verified": true, "created_at": "2026-01-01T00:00:00Z",
		}
	})
	api.OnRequest("PUT", "/api/organizations/1/projects/2", func(r *http.Request) (int, any) {
		_ = json.NewDecoder(r.Body).Decode(&projBody)
		return 200, map[string]any{
			"id": 2, "name": "Infra", "description": "core", "user_id": 1, "created_at": "2026-01-01T00:00:00Z",
		}
	})

	runCLIOut(t, "contact-method", "update", "5", "--enabled=false")
	if cmBody == nil || cmBody["enabled"] != false {
		t.Fatalf("contact-method update body = %#v, want enabled=false", cmBody)
	}
	// --kind must not be accepted on update
	if err := runCLIErr(t, "contact-method", "update", "5", "--kind", "sms"); exitCode(err) != 2 {
		t.Fatalf("contact-method update --kind should fail with exit 2, got %v", err)
	}

	runCLIOut(t, "--org", "1", "project", "update", "2", "--description", "core")
	if projBody == nil || projBody["description"] != "core" {
		t.Fatalf("project update body = %#v, want description=core", projBody)
	}
}

func TestOrgGetAcceptsNumericIDAndApplyHelpClean(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/organizations/1", 200, map[string]any{
		"id": 1, "name": "Systeam", "slug": "systeam",
	})

	out := runCLIOut(t, "org", "get", "1")
	if !strings.Contains(out, "systeam") {
		t.Fatalf("org get 1 output = %q", out)
	}

	helpOut, _, code := runCLISeparate(t, "apply", "--help")
	if code != 0 || strings.Contains(helpOut, "--file get -o yaml") {
		t.Fatalf("apply --help still has broken flag type: %q", helpOut)
	}
}

func TestV050IntegrationKeyUpdateAndIncidentCheckIDFilter(t *testing.T) {
	api := newFakeAPI(t)
	var ikPatch map[string]any
	api.OnRequest("PATCH", "/api/organizations/1/integration-keys/9", func(r *http.Request) (int, any) {
		_ = json.NewDecoder(r.Body).Decode(&ikPatch)
		return 200, map[string]any{
			"id": 9, "name": "prom", "alert_timeout_seconds": 1800, "is_active": true,
		}
	})
	api.On("GET", "/api/incidents", 200, map[string]any{
		"incidents": []map[string]any{
			{"start_log_id": 88, "check_id": 392, "check_name": "web", "max_status": "DOWN", "started_at": "2026-01-01T00:00:00Z"},
		},
	})

	runCLIOut(t, "--org", "1", "integration-key", "update", "9", "--alert-timeout-seconds", "1800")
	if ikPatch == nil || ikPatch["alert_timeout_seconds"] != float64(1800) {
		t.Fatalf("integration-key update body = %#v, want alert_timeout_seconds=1800", ikPatch)
	}

	runCLIOut(t, "incident", "list", "--check-id", "392", "-o", "json")
	if got := api.query("GET", "/api/incidents").Get("check_id"); got != "392" {
		t.Fatalf("incident list --check-id sent check_id=%q, want 392", got)
	}
}
