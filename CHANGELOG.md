# Changelog

## Unreleased (v0.4.0)

### Breaking Changes
- Single-resource commands (`<resource> get`, `create`, `update`, `incident get/acknowledge/resolve`, `agent token`, `probe http/tls`, `version`, `auth whoami`, `config current-context`, `verify`) now output a single JSON/YAML object (`{...}`) instead of a 1-element array (`[{...}]`) when `-o json` or `-o yaml` is used. Update scripts that indexed `jq '.[0]'` to read the object directly. `list` commands continue to return arrays.
- `<resource> get -o json|yaml` now includes `"kind": "<resource>"`, and `check get` / `org get` now emit the full API object (instead of only display columns) so `syschecks <resource> get <id> -o yaml | syschecks apply -f -` works directly without edits. Note: only `get` emits `kind`; `create` and `update` outputs do not include `kind`.
- `check get -o json|yaml` omits secret fields (`auth_password`, `auth_bearer_token`, `db_password`, `ftp_password`, `http_headers`, `http_form_login_data`, `api_scenario_secrets`) by default so secrets are not printed to terminals or CI logs. Pass `--show-secrets` to include them.

### Enhancements
- `apply -f` accepts both single-object documents and legacy 1-element array documents for backwards compatibility, and strips null/redacted secret placeholders on update so server-side secrets are preserved.
- `incident get` in default table mode renders a vertical `FIELD / VALUE` detail view instead of a wide horizontal table.
