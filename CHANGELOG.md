# Changelog

## Unreleased (v0.4.0)

### Breaking Changes
- Single-resource commands (`<resource> get`, `create`, `update`, `incident get/acknowledge/resolve`, `agent token`, `probe http/tls`, `version`, `auth whoami`, `config current-context`, `verify`) now output a single JSON/YAML object (`{...}`) instead of a 1-element array (`[{...}]`) when `-o json` or `-o yaml` is used. Update scripts that indexed `jq '.[0]'` to read the object directly. `list` commands continue to return arrays.
- `<resource> get -o json|yaml` now includes `"kind": "<resource>"`, and `check get` / `org get` now emit the full API object (instead of only display columns) so `syschecks <resource> get <id> -o yaml | syschecks apply -f -` works directly without edits. Note: only `get` emits `kind`; `create` and `update` outputs do not include `kind`.
- `check get -o json|yaml` omits secret fields (`auth_password`, `auth_bearer_token`, `db_password`, `ftp_password`, `http_headers`, `http_form_login_data`, `api_scenario_secrets`) by default so secrets are not printed to terminals or CI logs. Pass `--show-secrets` to include them.
- `check run --wait` exits with code `3` (completed without run correlation) when a newer result is observed while backend `run-now` does not yet return a run correlation token, rather than exiting `0`/`1`. CI scripts using `--wait` must parse stdout for the observed status (`UP`/`DOWN`).

### Enhancements
- `apply -f` accepts both single-object documents and legacy 1-element array documents for backwards compatibility. On `check` updates, any secret field that is null, a placeholder, or a map containing a null/placeholder entry is omitted whole so partial maps never wipe other stored keys; on `notification` updates, backend `"******"` masks and unset `null` values are passed through unchanged for `_unmask_config`, while non-backend placeholders on `SECRET_CONFIG_KEYS` are rewritten to `"******"`.
- `incident get` in default table mode renders a vertical `FIELD / VALUE` detail view instead of a wide horizontal table.
