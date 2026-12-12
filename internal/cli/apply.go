package cli

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/systeampl/syschecks-cli/internal/clierr"
	"github.com/systeampl/syschecks-cli/internal/output"
	yaml "sigs.k8s.io/yaml"
)

type applyResult struct {
	Kind   string
	Action string
	ID     any
	Name   string
	Item   map[string]any
}

func applyResultName(item map[string]any) string {
	for _, key := range []string{"name", "slug", "label"} {
		if s, ok := item[key].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// bodyFromFlagsAndFile builds a request body from an optional -f document
// overlaid by any changed field flags: the file supplies a base
// map[string]any (via sigs.k8s.io/yaml, which converts YAML to JSON first so
// numbers/bools land as the same Go types the SDK models expect), then each
// Field whose flag was Changed replaces that key — flags win over the file.
// enforceRequired gates the missing-required-field check (on for create, off
// for update); a Required field satisfied only by the file, with no matching
// flag set, still counts as satisfied. This supersedes Task 1's
// flags-only bodyFromFlags.
func bodyFromFlagsAndFile(cmd *cobra.Command, fields []Field, fv *fieldValues, file string, enforceRequired bool) (map[string]any, error) {
	body := map[string]any{}
	if file != "" {
		b, err := os.ReadFile(file)
		if err != nil {
			return nil, clierr.Config("reading -f %s: %v", file, err)
		}
		if err := yaml.Unmarshal(b, &body); err != nil {
			return nil, clierr.Config("parsing -f %s: %v", file, err)
		}
		if body == nil {
			body = map[string]any{}
		}
	}
	for _, f := range fields {
		if !cmd.Flags().Changed(f.Name) {
			continue
		}
		switch f.Kind {
		case "int":
			body[f.JSONKey] = *fv.ints[f.Name]
		case "bool":
			body[f.JSONKey] = *fv.bools[f.Name]
		default:
			body[f.JSONKey] = *fv.strs[f.Name]
		}
	}
	if enforceRequired {
		for _, f := range fields {
			if !f.Required {
				continue
			}
			if _, ok := body[f.JSONKey]; !ok {
				return nil, clierr.Config("missing required flag --%s (and no -f value for %q)", f.Name, f.JSONKey)
			}
		}
	}
	return body, nil
}

// newApplyCmd builds the `apply -f <file>` command: it splits file into one
// or more YAML documents (separated by a line that is exactly "---", the
// standard YAML document separator), and for each non-empty document reads
// its "kind" field, looks up that name in the resource registry, and
// dispatches to the resource's updateFn (when the document carries an "id")
// or createFn (otherwise). Org scope for each document is resolved from the
// dispatched resource's own OrgMode, exactly like the generic create/update
// leaves in crud.go.
func newApplyCmd() *cobra.Command {
	var file string
	c := &cobra.Command{
		Use:   "apply",
		Short: "Create or update resources from a YAML/JSON file (kind: <resource> per document)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			b, err := readApplySource(cmd, file)
			if err != nil {
				return clierr.Config("reading -f %s: %v", file, err)
			}
			env, err := cmdEnv(cmd)
			if err != nil {
				return err
			}
			structured := env.Format == "json" || env.Format == "yaml"
			var rows []map[string]any
			for i, doc := range splitYAMLDocs(b) {
				if len(bytes.TrimSpace(doc)) == 0 {
					continue
				}
				res, err := applyDoc(cmd, env, doc)
				if err != nil {
					if structured && len(rows) > 0 {
						// apply is sequential and non-transactional: flush already-committed
						// results to stdout so callers retain created/updated IDs even when a
						// later document fails.
						_ = renderTable(cmd.OutOrStdout(), env.Format, env.Quiet, env.NoColor, output.Table{
							Cols: []string{"kind", "id", "action", "name"},
							Rows: rows,
						})
					}
					return clierr.Config("document %d: %v", i+1, err)
				}
				if structured {
					row := map[string]any{
						"kind":   res.Kind,
						"id":     res.ID,
						"action": res.Action,
					}
					if res.Name != "" {
						row["name"] = res.Name
					}
					rows = append(rows, row)
					continue
				}
				if env.Quiet {
					fmt.Fprintf(cmd.OutOrStdout(), "%v\n", res.ID)
					continue
				}
				if res.Name != "" {
					fmt.Fprintf(cmd.OutOrStdout(), "%s/%v %s (%s)\n", res.Kind, res.ID, res.Action, res.Name)
				} else {
					fmt.Fprintf(cmd.OutOrStdout(), "%s/%v %s\n", res.Kind, res.ID, res.Action)
				}
			}
			if structured {
				return renderTable(cmd.OutOrStdout(), env.Format, env.Quiet, env.NoColor, output.Table{
					Cols: []string{"kind", "id", "action", "name"},
					Rows: rows,
				})
			}
			return nil
		},
	}
	c.Flags().StringVarP(&file, "file", "f", "", "path to a YAML/JSON file with one or more documents to apply ('-' reads stdin, e.g. get -o yaml | apply -f -)")
	_ = c.MarkFlagRequired("file")
	return c
}

// readApplySource reads -f's document bytes: "-" reads cmd's stdin (so
// `get -o yaml | apply -f -` can pipe a document straight in without a
// temp file), anything else is a path read via os.ReadFile.
func readApplySource(cmd *cobra.Command, file string) ([]byte, error) {
	if file == "-" {
		return io.ReadAll(cmd.InOrStdin())
	}
	return os.ReadFile(file)
}

// splitYAMLDocs splits b into documents on any line that is exactly "---"
// (surrounding whitespace ignored), the standard YAML document separator.
// A file with no separator at all yields a single document (the whole file).
func splitYAMLDocs(b []byte) [][]byte {
	var docs [][]byte
	var cur bytes.Buffer
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 0, 64*1024), 10*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "---" {
			docs = append(docs, append([]byte(nil), cur.Bytes()...))
			cur.Reset()
			continue
		}
		cur.WriteString(line)
		cur.WriteByte('\n')
	}
	docs = append(docs, append([]byte(nil), cur.Bytes()...))
	return docs
}

// applyDoc parses one document, resolves its resource by "kind", and
// dispatches to createFn/updateFn depending on whether "id" is present. For
// backwards compatibility with pre-v0.4.0 `get -o yaml` output, a 1-element
// array document is unwrapped automatically.
func applyDoc(cmd *cobra.Command, env *cmdCtx, doc []byte) (*applyResult, error) {
	var m map[string]any
	if err := yaml.Unmarshal(doc, &m); err != nil {
		var arr []map[string]any
		if arrErr := yaml.Unmarshal(doc, &arr); arrErr != nil {
			return nil, fmt.Errorf("parsing document: %w", err)
		}
		if len(arr) != 1 {
			return nil, clierr.Config("array document has %d items; pass a single object or separate documents with ---", len(arr))
		}
		m = arr[0]
	}
	kind, _ := m["kind"].(string)
	if kind == "" {
		return nil, clierr.Config("document missing required \"kind\" field")
	}
	r, ok := registry[kind]
	if !ok {
		return nil, clierr.Config("unknown kind %q", kind)
	}
	orgID, err := resolveResourceOrg(cmd, env, r.Org)
	if err != nil {
		return nil, err
	}
	body := map[string]any{}
	for k, v := range m {
		if k == "kind" || k == "id" {
			continue
		}
		body[k] = v
	}
	if idRaw, present := m["id"]; present && idRaw != nil {
		id, err := toIntID(idRaw)
		if err != nil {
			return nil, clierr.Config("invalid id %v: %v", idRaw, err)
		}
		if r.updateFn == nil {
			return nil, clierr.Config("%s does not support update", kind)
		}
		sanitizeUpdateSecrets(kind, body)
		item, err := r.updateFn(env, orgID, id, body)
		if err != nil {
			return nil, err
		}
		return &applyResult{Kind: kind, Action: "updated", ID: item["id"], Name: applyResultName(item), Item: item}, nil
	}
	if r.createFn == nil {
		return nil, clierr.Config("%s does not support create", kind)
	}
	item, err := r.createFn(env, orgID, body)
	if err != nil {
		return nil, err
	}
	return &applyResult{Kind: kind, Action: "created", ID: item["id"], Name: applyResultName(item), Item: item}, nil
}

const backendSecretMask = "******"

// notificationSecretConfigKeys mirrors backend SECRET_CONFIG_KEYS
// (healthchecks-backend/app/api/notification_channels.py) 1:1. Backend
// _unmask_config requires the client to echo back "******" to preserve a
// stored secret, and rejects "******" with 400 if no secret is stored.
var notificationSecretConfigKeys = map[string]bool{
	"access_token":   true,
	"account_sid":    true,
	"api_key":        true,
	"api_token":      true,
	"auth_id":        true,
	"auth_token":     true,
	"bot_token":      true,
	"client_secret":  true,
	"connection_id":  true,
	"routing_key":    true,
	"signing_secret": true,
	"smtp_password":  true,
	"url":            true,
	"webhook_secret": true,
	"webhook_url":    true,
}

// isRedactedPlaceholder reports whether v is a mask sentinel or manual
// redaction placeholder that must never overwrite a real secret on update.
func isRedactedPlaceholder(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	switch s {
	case "***", backendSecretMask, "<redacted>", "[REDACTED]":
		return true
	default:
		return false
	}
}

// containsNilOrPlaceholder reports whether v is nil, a redaction placeholder,
// or a container holding any nil or redaction placeholder entry.
func containsNilOrPlaceholder(v any) bool {
	if v == nil || isRedactedPlaceholder(v) {
		return true
	}
	switch sub := v.(type) {
	case map[string]any:
		for _, sv := range sub {
			if containsNilOrPlaceholder(sv) {
				return true
			}
		}
	case []any:
		for _, sv := range sub {
			if containsNilOrPlaceholder(sv) {
				return true
			}
		}
	}
	return false
}

// sanitizeUpdateSecrets protects stored secrets during `apply` updates with
// per-resource semantics matching the backend:
//   - check: only checkSecretFields are touched; if a field is nil, a
//     redaction placeholder, or a map/slice containing any nil or placeholder
//     entry, the whole field is omitted (the backend replaces map secret fields
//     whole when non-null, so stripping only one key would delete the others).
//   - notification: backend _unmask_config requires "******" to be echoed back
//     unchanged for stored secrets, and returns 400 if "******" is sent for an
//     unset secret (which GET returns as null). Leave nil and "******"
//     untouched; rewrite only non-backend placeholders ("***", "<redacted>",
//     "[REDACTED]") on SECRET_CONFIG_KEYS to "******".
//   - all other kinds: untouched.
func sanitizeUpdateSecrets(kind string, body map[string]any) {
	switch kind {
	case "check":
		for k := range checkSecretFields {
			v, exists := body[k]
			if !exists {
				continue
			}
			if containsNilOrPlaceholder(v) {
				delete(body, k)
			}
		}
	case "notification":
		cfg, ok := body["config"].(map[string]any)
		if !ok {
			return
		}
		for sk, sv := range cfg {
			if !notificationSecretConfigKeys[sk] {
				continue
			}
			if sv == nil || sv == backendSecretMask {
				continue
			}
			if isRedactedPlaceholder(sv) {
				cfg[sk] = backendSecretMask
			}
		}
	}
}

// toIntID normalizes a document's "id" value (a float64 after the YAML->JSON
// conversion for a bare number, or a string) to an int.
func toIntID(v any) (int, error) {
	switch t := v.(type) {
	case float64:
		return int(t), nil
	case int:
		return t, nil
	case string:
		return strconv.Atoi(t)
	default:
		return 0, fmt.Errorf("unsupported id type %T", v)
	}
}
