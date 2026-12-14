package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	yaml "sigs.k8s.io/yaml"
)

// TestRoundTripCheckGetYAMLToApplyUpdate proves that `check get <id> -o yaml`
// emits a single full check object carrying "kind: check" and pipes directly
// into `apply -f -` without manual unwrapping or editing.
func TestRoundTripCheckGetYAMLToApplyUpdate(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/checks/55", 200, map[string]any{
		"id": 55, "name": "web", "type": "http", "status": "UP", "url": "https://example.com/health",
		"interval": 60, "project_id": 7,
		"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
	})

	out := runCLIOut(t, "check", "get", "55", "-o", "yaml")

	var row map[string]any
	if err := yaml.Unmarshal([]byte(out), &row); err != nil {
		t.Fatalf("unmarshaling check get -o yaml as single object: %v\noutput: %s", err, out)
	}
	if row["kind"] != "check" {
		t.Fatalf("check get -o yaml kind = %v, want check (row=%#v)", row["kind"], row)
	}
	for _, want := range []string{"id", "name", "type", "status", "url", "interval", "project_id", "created_at", "updated_at", "uuid"} {
		if _, ok := row[want]; !ok {
			t.Fatalf("check get -o yaml missing %q: %#v", want, row)
		}
	}

	var gotBody map[string]any
	api.OnRequest("PUT", "/api/checks/55", func(r *http.Request) (int, any) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding apply PUT body: %v", err)
		}
		return 200, map[string]any{
			"id": 55, "name": "web", "type": "http", "status": "UP", "url": "https://example.com/health",
			"interval": 60, "project_id": 7,
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
		}
	})

	// Direct pipe: no edits, no kind injection, no array unwrapping.
	if _, err := runCLI(t, out, "apply", "-f", "-"); err != nil {
		t.Fatalf("direct pipe check get -o yaml | apply -f -: %v", err)
	}

	if gotBody == nil {
		t.Fatal("apply -f - never PUT /api/checks/55")
	}
	if gotBody["url"] != "https://example.com/health" {
		t.Fatalf("apply PUT body url = %v, want https://example.com/health", gotBody["url"])
	}
	if gotBody["interval"] != float64(60) {
		t.Fatalf("apply PUT body interval = %v, want 60", gotBody["interval"])
	}
	for _, forbidden := range []string{"status", "id", "kind"} {
		if _, ok := gotBody[forbidden]; ok {
			t.Fatalf("apply PUT body must not carry %q: %#v", forbidden, gotBody)
		}
	}
}

// TestRoundTripTeamGetYAMLToApplyUpdate verifies direct `team get -o yaml | apply -f -`.
func TestRoundTripTeamGetYAMLToApplyUpdate(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/organizations/1/teams/7", 200, map[string]any{
		"id": 7, "name": "Platform", "slug": "platform", "organization_id": 1,
		"description": "owns the platform", "created_by_id": 1, "is_active": true,
		"member_count": 3, "integration_key_count": 0, "policy_count": 0,
		"project_count": 0, "schedule_count": 0, "members": []map[string]any{},
	})

	out := runCLIOut(t, "--org", "1", "team", "get", "7", "-o", "yaml")

	var row map[string]any
	if err := yaml.Unmarshal([]byte(out), &row); err != nil {
		t.Fatalf("unmarshaling team get -o yaml as single object: %v\noutput: %s", err, out)
	}
	if row["kind"] != "team" {
		t.Fatalf("team get -o yaml kind = %v, want team", row["kind"])
	}
	for _, want := range []string{"id", "name", "slug", "description", "organization_id", "member_count"} {
		if _, ok := row[want]; !ok {
			t.Fatalf("team get -o yaml missing %q: %#v", want, row)
		}
	}

	var gotBody map[string]any
	api.OnRequest("PUT", "/api/organizations/1/teams/7", func(r *http.Request) (int, any) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding apply PUT body: %v", err)
		}
		return 200, map[string]any{
			"id": 7, "name": "Platform", "slug": "platform", "organization_id": 1,
			"description": "owns the platform", "created_by_id": 1, "is_active": true,
			"member_count": 3,
		}
	})

	if _, err := runCLI(t, out, "--org", "1", "apply", "-f", "-"); err != nil {
		t.Fatalf("direct pipe team get -o yaml | apply -f -: %v", err)
	}
	if gotBody == nil || gotBody["name"] != "Platform" || gotBody["description"] != "owns the platform" {
		t.Fatalf("apply PUT body = %#v, want name=Platform description='owns the platform'", gotBody)
	}
	for _, forbidden := range []string{"id", "kind", "slug", "member_count"} {
		if _, ok := gotBody[forbidden]; ok {
			t.Fatalf("apply PUT body must not carry %q: %#v", forbidden, gotBody)
		}
	}
}

// TestCheckGetOmitsSecretsByDefaultAndPreservesOnApply verifies that secret
// fields returned by the API are omitted by default in `check get -o json|yaml`,
// opt-in via `--show-secrets`, and never overwritten during `get | apply -f -`.
// The API masks every custom header value as "********", so the fixture
// mirrors that: `--show-secrets` prints header names with masked values.
func TestCheckGetOmitsSecretsByDefaultAndPreservesOnApply(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/checks/56", 200, map[string]any{
		"id": 56, "name": "sec", "type": "http", "status": "UP", "url": "https://example.com",
		"auth_password":        "super-secret-auth",
		"auth_bearer_token":    "super-secret-bearer",
		"db_password":          "super-secret-db",
		"ftp_password":         "super-secret-ftp",
		"http_headers":         map[string]any{"Authorization": "********"},
		"http_form_login_data": map[string]any{"password": "form-secret"},
		"api_scenario_secrets": map[string]any{"api_key": "scen-secret"},
		"created_at":           "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
	})

	yamlOut := runCLIOut(t, "check", "get", "56", "-o", "yaml")
	jsonOut := runCLIOut(t, "check", "get", "56", "-o", "json")
	for _, secret := range []string{"super-secret-auth", "super-secret-bearer", "super-secret-db", "super-secret-ftp", "Authorization", "form-secret", "scen-secret"} {
		if strings.Contains(yamlOut, secret) || strings.Contains(jsonOut, secret) {
			t.Fatalf("check get leaked secret %q by default", secret)
		}
	}

	// Explicit --show-secrets includes them when requested.
	shownOut := runCLIOut(t, "check", "get", "56", "-o", "json", "--show-secrets")
	if !strings.Contains(shownOut, "super-secret-auth") || !strings.Contains(shownOut, "super-secret-db") {
		t.Fatalf("check get --show-secrets did not include secret fields: %s", shownOut)
	}
	if !strings.Contains(shownOut, `"Authorization": "********"`) {
		t.Fatalf("check get --show-secrets must print header names with the API's masked \"********\" values: %s", shownOut)
	}

	// Round-tripping the redacted YAML through apply must omit all secret fields
	// so server-side secrets are preserved rather than cleared or overwritten.
	var gotBody map[string]any
	api.OnRequest("PUT", "/api/checks/56", func(r *http.Request) (int, any) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding apply PUT body: %v", err)
		}
		return 200, map[string]any{
			"id": 56, "name": "sec", "type": "http", "status": "UP", "url": "https://example.com",
			"created_at": "2026-01-01T00:00:00Z", "updated_at": "2026-01-01T00:00:00Z", "uuid": "u",
		}
	})
	if _, err := runCLI(t, yamlOut, "apply", "-f", "-"); err != nil {
		t.Fatalf("apply redacted check yaml: %v", err)
	}
	for k := range checkSecretFields {
		if _, present := gotBody[k]; present {
			t.Fatalf("apply PUT body must not send omitted secret field %q: %#v", k, gotBody)
		}
	}
}

// TestRoundTripNotificationGetYAMLPreservesMaskOnApply verifies that
// `notification get <id> -o yaml | apply -f -` preserves the backend's "******"
// secret mask in config so _unmask_config keeps stored secrets intact, while
// leaving unset null secret keys (e.g. webhook_secret: null) as null so the
// backend does not reject the update with 400.
func TestRoundTripNotificationGetYAMLPreservesMaskOnApply(t *testing.T) {
	api := newFakeAPI(t)
	api.On("GET", "/api/notification-channels/3", 200, map[string]any{
		"id": 3, "name": "ops-webhook", "channel_type": "webhook", "is_active": true,
		"organization_id": 1, "created_at": "2026-01-01T00:00:00Z",
		"config": map[string]any{
			"url":            "******",
			"method":         "POST",
			"webhook_secret": nil,
		},
	})

	yamlOut := runCLIOut(t, "notification", "get", "3", "-o", "yaml")

	var gotBody map[string]any
	api.OnRequest("PUT", "/api/notification-channels/3", func(r *http.Request) (int, any) {
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatalf("decoding notification apply PUT body: %v", err)
		}
		return 200, map[string]any{
			"id": 3, "name": "ops-webhook", "channel_type": "webhook", "is_active": true,
			"organization_id": 1, "created_at": "2026-01-01T00:00:00Z",
			"config": map[string]any{"url": "******", "method": "POST", "webhook_secret": nil},
		}
	})

	if _, err := runCLI(t, yamlOut, "apply", "-f", "-"); err != nil {
		t.Fatalf("direct pipe notification get -o yaml | apply -f -: %v", err)
	}
	cfg, ok := gotBody["config"].(map[string]any)
	if !ok {
		t.Fatalf("notification PUT body missing config: %#v", gotBody)
	}
	if cfg["url"] != "******" {
		t.Fatalf("notification PUT config.url = %#v, want \"******\" preserved for backend _unmask_config", cfg["url"])
	}
	ws, exists := cfg["webhook_secret"]
	if !exists || ws != nil {
		t.Fatalf("notification PUT config.webhook_secret = %#v (exists=%v), want nil left untouched", ws, exists)
	}
	if cfg["method"] != "POST" {
		t.Fatalf("notification PUT config.method = %#v, want POST", cfg["method"])
	}
}
