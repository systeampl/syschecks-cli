package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/systeampl/syschecks-cli/internal/clierr"
	yaml "sigs.k8s.io/yaml"
)

// registerTestResource registers r in the package-level registry for the
// duration of the test and removes it (and its aliases) on cleanup, so
// synthetic resources used to test the apply mechanism never leak into other
// tests that iterate the registry.
func registerTestResource(t *testing.T, r *Resource) {
	t.Helper()
	register(r)
	t.Cleanup(func() {
		delete(registry, r.Name)
		for _, a := range r.Aliases {
			delete(registry, a)
		}
	})
}

// writeTempFile writes content to a new file under t.TempDir() and returns
// its path, for handing to `-f`.
func writeTempFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("writing %s: %v", p, err)
	}
	return p
}

// TestApplyDispatchesMultiDocToCreateAndUpdate covers the apply mechanism
// against two synthetic in-memory resources (real check/notification-channel
// resources don't exist until Task 3): a two-document file, one doc with no
// id (must route to createFn) and one with an id (must route to updateFn).
func TestApplyDispatchesMultiDocToCreateAndUpdate(t *testing.T) {
	setCrudTestEnv(t)

	var created map[string]any
	widget := &Resource{
		Name: "widget", Cols: []string{"id", "name"}, Org: OrgNone,
		Fields: []Field{{Name: "name", JSONKey: "name", Kind: "string"}},
		createFn: func(env *cmdCtx, o *int, b map[string]any) (map[string]any, error) {
			created = b
			return map[string]any{"id": 1, "name": b["name"]}, nil
		},
	}
	registerTestResource(t, widget)

	var updatedID int
	var updatedBody map[string]any
	gadget := &Resource{
		Name: "gadget", Cols: []string{"id", "label"}, Org: OrgNone,
		Fields: []Field{{Name: "label", JSONKey: "label", Kind: "string"}},
		updateFn: func(env *cmdCtx, o *int, id int, b map[string]any) (map[string]any, error) {
			updatedID = id
			updatedBody = b
			return map[string]any{"id": id, "label": b["label"]}, nil
		},
	}
	registerTestResource(t, gadget)

	doc := "kind: widget\nname: widget-one\n---\nkind: gadget\nid: 5\nlabel: gadget-five\n"
	path := writeTempFile(t, "apply.yaml", doc)

	cmd := newApplyCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"-f", path})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("apply -f %s: %v\noutput: %s", path, err, buf.String())
	}

	if created == nil || created["name"] != "widget-one" {
		t.Fatalf("createFn body = %#v, want name=widget-one", created)
	}
	if updatedID != 5 {
		t.Fatalf("updateFn id = %d, want 5", updatedID)
	}
	if updatedBody == nil || updatedBody["label"] != "gadget-five" {
		t.Fatalf("updateFn body = %#v, want label=gadget-five", updatedBody)
	}
	// The id/kind bookkeeping fields must not leak into the request body.
	if _, ok := updatedBody["id"]; ok {
		t.Fatalf("updateFn body must not contain id: %#v", updatedBody)
	}
	if _, ok := updatedBody["kind"]; ok {
		t.Fatalf("updateFn body must not contain kind: %#v", updatedBody)
	}
	wantOut := "widget/1 created (widget-one)\ngadget/5 updated (gadget-five)\n"
	if buf.String() != wantOut {
		t.Fatalf("apply default stdout = %q, want %q", buf.String(), wantOut)
	}
}

// TestApplyUnknownKindIsConfigError checks that a document whose kind has no
// registry entry fails with clierr.Config (exit code 2), not a panic or a
// silent no-op.
func TestApplyUnknownKindIsConfigError(t *testing.T) {
	setCrudTestEnv(t)
	path := writeTempFile(t, "apply.yaml", "kind: no-such-resource\nname: x\n")

	cmd := newApplyCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"-f", path})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("apply with unknown kind: want error, got nil")
	}
	if code := clierr.Code(err); code != 2 {
		t.Fatalf("clierr.Code(%v) = %d, want 2 (clierr.Config)", err, code)
	}
}

// TestApplyRequiresFileFlag checks that omitting -f is itself a config error
// rather than a nil-dereference or a silent no-op.
func TestApplyRequiresFileFlag(t *testing.T) {
	setCrudTestEnv(t)
	cmd := newApplyCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("apply with no -f: want error, got nil")
	}
	if code := clierr.Code(err); code != 2 {
		t.Fatalf("clierr.Code(%v) = %d, want 2 (clierr.Config)", err, code)
	}
}

func TestApplyUnwrapsSingleElementArrayForBackwardsCompat(t *testing.T) {
	setCrudTestEnv(t)
	var updatedID int
	var updatedBody map[string]any
	r := &Resource{
		Name: "compat", Cols: []string{"id", "name"}, Org: OrgNone,
		Fields: []Field{{Name: "name", JSONKey: "name", Kind: "string"}},
		updateFn: func(env *cmdCtx, o *int, id int, b map[string]any) (map[string]any, error) {
			updatedID = id
			updatedBody = b
			return map[string]any{"id": id, "name": b["name"]}, nil
		},
	}
	registerTestResource(t, r)

	path := writeTempFile(t, "legacy.yaml", "- kind: compat\n  id: 9\n  name: legacy-item\n")
	cmd := newApplyCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"-f", path})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("apply legacy 1-element array: %v", err)
	}
	if updatedID != 9 || updatedBody["name"] != "legacy-item" {
		t.Fatalf("updatedID=%d body=%#v, want id=9 name=legacy-item", updatedID, updatedBody)
	}
}

func TestApplyUpdateSanitizesSecretsPerResourceKind(t *testing.T) {
	// 1) check: omits any secret field that is nil, a placeholder, or a map
	// containing any nil/placeholder entry (backend replaces secret maps whole);
	// leaves clean secret maps and non-secret fields untouched.
	checkBody := map[string]any{
		"name":                 "keep",
		"description":          "***", // non-secret field must NOT be stripped
		"auth_password":        nil,
		"db_password":          "******",
		"ftp_password":         "***",
		"http_form_login_data": map[string]any{"password": nil},
		"api_scenario_secrets": map[string]any{"A": "***", "B": "new"},
		"http_headers":         map[string]any{"X-Env": "prod"},
	}
	sanitizeUpdateSecrets("check", checkBody)
	if checkBody["description"] != "***" {
		t.Fatalf("check non-secret description was unexpectedly modified: %#v", checkBody)
	}
	for _, k := range []string{"auth_password", "db_password", "ftp_password", "http_form_login_data", "api_scenario_secrets"} {
		if _, ok := checkBody[k]; ok {
			t.Fatalf("check update must omit whole secret field %q when nil/placeholder is present: %#v", k, checkBody)
		}
	}
	hdrs, _ := checkBody["http_headers"].(map[string]any)
	if hdrs["X-Env"] != "prod" {
		t.Fatalf("check clean http_headers map must remain intact: %#v", checkBody["http_headers"])
	}

	// 2) notification: preserves "******" mask and leaves nil untouched (backend
	// _unmask_config returns 400 if "******" is sent for an unset secret);
	// rewrites only non-backend placeholders on SECRET_CONFIG_KEYS to "******",
	// and does not touch non-backend keys like "password"/"secret"/"token".
	notifBody := map[string]any{
		"name": "ops-hook",
		"config": map[string]any{
			"url":            "******",
			"webhook_url":    "******",
			"webhook_secret": nil,
			"smtp_password":  nil,
			"api_token":      "***",
			"auth_token":     "<redacted>",
			"secret":         "***", // not in backend SECRET_CONFIG_KEYS -> untouched
			"channel":        "#ops",
		},
	}
	sanitizeUpdateSecrets("notification", notifBody)
	cfg := notifBody["config"].(map[string]any)
	for _, k := range []string{"url", "webhook_url", "api_token", "auth_token"} {
		if cfg[k] != "******" {
			t.Fatalf("notification config[%q] = %#v, want \"******\"", k, cfg[k])
		}
	}
	for _, k := range []string{"webhook_secret", "smtp_password"} {
		v, exists := cfg[k]
		if !exists || v != nil {
			t.Fatalf("notification config[%q] = %#v (exists=%v), want nil left untouched", k, v, exists)
		}
	}
	if cfg["secret"] != "***" {
		t.Fatalf("notification non-backend key config.secret = %#v, want \"***\" untouched", cfg["secret"])
	}
	if cfg["channel"] != "#ops" {
		t.Fatalf("notification config channel = %#v, want #ops", cfg["channel"])
	}

	// 3) other kinds: completely untouched even if a field literally holds "***".
	otherBody := map[string]any{"name": "t", "description": "***", "secret": nil}
	sanitizeUpdateSecrets("team", otherBody)
	if otherBody["description"] != "***" {
		t.Fatalf("non-check/non-notification resource was modified: %#v", otherBody)
	}
}

// TestBodyFromFlagsAndFileFlagOverridesFile drives the real `create` leaf
// (through the factory, exactly like TestFactoryBuildsCrudAndRoutesFlags in
// crud_test.go) with both -f and an overriding flag set, and checks the flag
// wins the merge while any file-only field still comes through.
func TestBodyFromFlagsAndFileFlagOverridesFile(t *testing.T) {
	setCrudTestEnv(t)
	var created map[string]any
	r := &Resource{
		Name: "widget2", Cols: []string{"id", "name", "note"}, Org: OrgNone,
		Fields: []Field{
			{Name: "name", JSONKey: "name", Kind: "string", Required: true},
			{Name: "note", JSONKey: "note", Kind: "string"},
		},
		createFn: func(env *cmdCtx, o *int, b map[string]any) (map[string]any, error) {
			created = b
			return map[string]any{"id": 9, "name": b["name"], "note": b["note"]}, nil
		},
	}
	cmd := newResourceCmd(r)

	path := writeTempFile(t, "partial.yaml", "name: file-name\nnote: file-note\n")

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"create", "--name", "flag-name", "-f", path})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute create -f: %v\noutput: %s", err, buf.String())
	}
	if created["name"] != "flag-name" {
		t.Fatalf("created[name] = %v, want flag-name (flag must win over file)", created["name"])
	}
	if created["note"] != "file-note" {
		t.Fatalf("created[note] = %v, want file-note (file-only field must come through)", created["note"])
	}
}

// TestBodyFromFlagsAndFileSatisfiesRequiredFromFile checks that a required
// field supplied only via -f (no matching flag set) satisfies the
// required-field check inherited from Task 1's bodyFromFlags.
func TestBodyFromFlagsAndFileSatisfiesRequiredFromFile(t *testing.T) {
	setCrudTestEnv(t)
	var created map[string]any
	r := &Resource{
		Name: "widget3", Cols: []string{"id", "name"}, Org: OrgNone,
		Fields: []Field{{Name: "name", JSONKey: "name", Kind: "string", Required: true}},
		createFn: func(env *cmdCtx, o *int, b map[string]any) (map[string]any, error) {
			created = b
			return map[string]any{"id": 9, "name": b["name"]}, nil
		},
	}
	cmd := newResourceCmd(r)
	path := writeTempFile(t, "full.yaml", "name: file-only-name\n")

	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs([]string{"create", "-f", path})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute create -f (required satisfied by file): %v\noutput: %s", err, buf.String())
	}
	if created["name"] != "file-only-name" {
		t.Fatalf("created[name] = %v, want file-only-name", created["name"])
	}
}

func TestApplyOutputModesQuietAndJSON(t *testing.T) {
	setCrudTestEnv(t)
	r := &Resource{
		Name: "anon", Cols: []string{"id"}, Org: OrgNone,
		createFn: func(env *cmdCtx, o *int, b map[string]any) (map[string]any, error) {
			res := map[string]any{"id": 1}
			if n, ok := b["name"]; ok {
				res["name"] = n
			}
			return res, nil
		},
	}
	registerTestResource(t, r)

	doc := "kind: anon\nname: alpha\n---\nkind: anon\n"
	path := writeTempFile(t, "multi.yaml", doc)

	// Default table output prints kind/id action (name) and omits () when unnamed.
	defaultOut, err := runCLI(t, "", "apply", "-f", path)
	if err != nil {
		t.Fatalf("apply default: %v", err)
	}
	wantDefault := "anon/1 created (alpha)\nanon/1 created\n"
	if defaultOut != wantDefault {
		t.Fatalf("default output = %q, want %q", defaultOut, wantDefault)
	}

	// Quiet mode keeps bare IDs one per line for shell pipelines.
	quietOut, err := runCLI(t, "", "apply", "-q", "-f", path)
	if err != nil {
		t.Fatalf("apply -q: %v", err)
	}
	if quietOut != "1\n1\n" {
		t.Fatalf("quiet output = %q, want %q", quietOut, "1\n1\n")
	}

	// JSON output returns structured rows with kind, id, action, and optional name.
	jsonOut, err := runCLI(t, "", "apply", "-o", "json", "-f", path)
	if err != nil {
		t.Fatalf("apply -o json: %v", err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(jsonOut), &rows); err != nil {
		t.Fatalf("unmarshal apply -o json: %v\noutput: %s", err, jsonOut)
	}
	if len(rows) != 2 {
		t.Fatalf("apply -o json len = %d, want 2: %s", len(rows), jsonOut)
	}
	if rows[0]["kind"] != "anon" || rows[0]["action"] != "created" || rows[0]["name"] != "alpha" {
		t.Fatalf("row[0] = %#v", rows[0])
	}
	if _, hasName := rows[1]["name"]; hasName {
		t.Fatalf("unnamed row[1] should omit name, got %#v", rows[1])
	}
}

func TestApplyStructuredFlushesPartialSuccessOnLaterDocError(t *testing.T) {
	setCrudTestEnv(t)
	calls := 0
	r := &Resource{
		Name: "partial", Cols: []string{"id", "name"}, Org: OrgNone,
		createFn: func(env *cmdCtx, o *int, b map[string]any) (map[string]any, error) {
			calls++
			if b["name"] == "boom" {
				return nil, fmt.Errorf("simulated server failure")
			}
			return map[string]any{"id": 42, "name": b["name"]}, nil
		},
	}
	registerTestResource(t, r)

	doc := "kind: partial\nname: first-ok\n---\nkind: partial\nname: boom\n"
	path := writeTempFile(t, "partial-fail.yaml", doc)

	// JSON mode: document 2 fails (non-zero exit), stdout still emits valid JSON
	// containing document 1's committed ID.
	jsonOut, jsonErr, jsonCode := runCLISeparate(t, "apply", "-o", "json", "-f", path)
	if jsonCode == 0 {
		t.Fatalf("expected non-zero exit code on doc 2 failure, stdout=%q stderr=%q", jsonOut, jsonErr)
	}
	var jsonRows []map[string]any
	if err := json.Unmarshal([]byte(jsonOut), &jsonRows); err != nil {
		t.Fatalf("partial JSON stdout is not valid JSON: %v\nstdout=%q\nstderr=%q", err, jsonOut, jsonErr)
	}
	if len(jsonRows) != 1 || jsonRows[0]["kind"] != "partial" || jsonRows[0]["action"] != "created" || jsonRows[0]["name"] != "first-ok" {
		t.Fatalf("partial JSON rows = %#v, want 1 row for first-ok", jsonRows)
	}
	if jsonRows[0]["id"] != float64(42) {
		t.Fatalf("partial JSON id = %#v, want 42", jsonRows[0]["id"])
	}

	// YAML mode: same partial-flush guarantee.
	yamlOut, yamlErr, yamlCode := runCLISeparate(t, "apply", "-o", "yaml", "-f", path)
	if yamlCode == 0 {
		t.Fatalf("expected non-zero exit code on doc 2 failure (yaml), stdout=%q stderr=%q", yamlOut, yamlErr)
	}
	var yamlRows []map[string]any
	if err := yaml.Unmarshal([]byte(yamlOut), &yamlRows); err != nil {
		t.Fatalf("partial YAML stdout is not valid YAML: %v\nstdout=%q\nstderr=%q", err, yamlOut, yamlErr)
	}
	if len(yamlRows) != 1 || yamlRows[0]["kind"] != "partial" || yamlRows[0]["action"] != "created" || yamlRows[0]["name"] != "first-ok" {
		t.Fatalf("partial YAML rows = %#v, want 1 row for first-ok", yamlRows)
	}
	if yamlRows[0]["id"] != float64(42) {
		t.Fatalf("partial YAML id = %#v, want 42", yamlRows[0]["id"])
	}
}
