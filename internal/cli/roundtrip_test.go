package cli

import (
	"encoding/json"
	"net/http"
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
	for _, forbidden := range []string{"id", "kind", "member_count"} {
		if _, ok := gotBody[forbidden]; ok {
			t.Fatalf("apply PUT body must not carry %q: %#v", forbidden, gotBody)
		}
	}
}
