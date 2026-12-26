# Changelog

## [Unreleased]

## [v0.7.0] - 2026-12-26

### Added
- **Postmortems:** `postmortem list`, `get`, `export` (Markdown or PDF, internal or customer version), `publish` and `unpublish` (status page).
- **Action items:** `action-item list` and `action-item jira`, which creates a Jira ticket with a Jira notification channel.

### Changed
- `github.com/systeampl/syschecks-go` upgraded to `v0.8.0`.

## [v0.6.0] - 2026-12-21

### Added
- **Run Now with a correlated result:** `check run <id|name>` (new aliases `checks` for the command and `run-now` for the verb, so `syschecks checks run-now 42 --wait` works) prints the queued run (`run_id`, `status`, `locations`). `--wait` now polls the run itself (`GET /api/checks/{id}/runs/{run_id}`) until `succeeded`, `failed` or `timeout` and prints its result (`UP`/`DOWN`/`DEGRADED`, response time, message or error). `-o json`/`-o yaml` print the full run, `-q` the run id.
- **Exit code `4` for HTTP 429:** a refused run (check cooling down, previous run pending, per-user 5/min or per-organization 30/min Run Now limit) prints the server's message (adding `(try again in N s)` from `Retry-After` only when the message does not already say "Try again in") and exits 4; `-o json` errors carry `retry_after`.

### Changed
- **Breaking for scripts:** `check run --wait` exits `0` when the run's check is UP, `1` when it is DOWN or DEGRADED, `2` when the run failed or timed out, or no result arrived within `--timeout`. It no longer exits `3`: that code meant "result not correlated with the triggered run", which the run id now guarantees. `clierr.Uncorrelated` is removed.
- `check run --timeout` defaults to `4m` (was `60s`): the server times a run on geo locations or private agents out after 3 minutes.
- `github.com/systeampl/syschecks-go` upgraded to `v0.7.0` (`GetCheckRun`, `WaitForCheckRun`, `Error.RetryAfter`). The SDK's new optional `params` argument on `NotificationChannels.UpdateChannel`/`DeleteChannel` is passed as `nil` (no behaviour change).
- **`check get --show-secrets` and `http_headers`:** The SysChecks API now masks every custom header value as `********` in check responses, so `--show-secrets` prints header names with `********` values, never the real values. The flag help says so. `internal/cli/roundtrip_test.go` now uses the masked fixture.

## [v0.5.2] - 2026-12-12

### Fixed
- **Check creation with `escalation_policy_id`:** Upgraded `github.com/systeampl/syschecks-go` to `v0.6.2` and added `--escalation-policy-id` to `check create`/`check update` so both `syschecks check create --escalation-policy-id <id>` and `syschecks apply -f` preserve `escalation_policy_id` on `POST /api/checks/`.

## [v0.5.1] - 2026-12-11

### Fixed
- **`generate terraform` / `generate opentofu` team import IDs:** `imports.tf` now emits composite `id = "<org_id>:<team_id>"` for `systeam_team` resources, matching `terraform-provider-systeam`'s `ImportState` format instead of a bare team ID.
- **`apply -f` multi-document output:** prints `<kind>/<id> created|updated (<name>)` per applied document instead of bare IDs, honors `-o json`/`-o yaml` for structured output, and preserves bare IDs under `-q`/`--quiet` for shell scripts.
- Documented `notification` channel `config` examples (comma-separated `email` `recipients` and `slack` `webhook_url`) in `README.md`.

## [v0.5.0] - 2026-12-11

### Enhancements
- Upgraded `github.com/systeampl/syschecks-go` from `v0.5.0` to `v0.6.1` (full parity with pinned Stage 0 curated OpenAPI contract `092977b31a4501727e6a0468b49be86a3de856b4`).
- Unlocked `status-page create --org`: `--org` (or active context org) now resolves and populates `organization_id` on `StatusPageCreate` instead of exiting with code 2; added `--organization-id`, `--accent-color`, and `--theme` flags to `status-page create`/`update`.
- Added `integration-key update <id> --alert-timeout-seconds <n>` (in-place PATCH without rotating the token) and `--alert-timeout-seconds` on `integration-key create`.
- Added server-side `--check-id <id>` filter on `incident list`.
- Added new backend parity flags: `check create`/`update` (`--bot-ua-comparison-enabled`, `--bot-ua-interval`), `check update` (`--dns-change-detection-enabled`, `--dns-change-alert-channel-ids`, `--dns-dnssec-enabled`), `escalation-policy` (`--reminder-interval-minutes`), `maintenance-window` (`--show-on-status-page`), `oncall-schedule` (`--rotation-start`, `--rotation-end`, `--rotation-length`, `--rotation-unit`), and `playbook create` (`--is-active`).
- Synchronized `internal/generate/schema.go` 1:1 with `terraform-provider-systeam v0.5.0` (16 new `systeam_check` attributes: `geo_excluded_locations`, `owner_user_id`, `bot_ua_*`, `flap_*`, `pagespeed_*`, `dns_change_*`, `dns_dnssec_enabled`) and bumped generated `provider.tf` constraint to `version = "~> 0.5"`.
- Replaced legacy example host in `README.md` with `https://syschecks.com` and added `doc_hygiene_test.go` blocking `api.syschecks.*` and `sk_` placeholders in CI.

## [v0.4.0]

### Breaking Changes
- Single-resource commands (`<resource> get`, `create`, `update`, `incident get/acknowledge/resolve`, `agent token`, `probe http/tls`, `version`, `auth whoami`, `config current-context`, `verify`) now output a single JSON/YAML object (`{...}`) instead of a 1-element array (`[{...}]`) when `-o json` or `-o yaml` is used. Update scripts that indexed `jq '.[0]'` to read the object directly. `list` commands continue to return arrays.
- `<resource> get -o json|yaml` now includes `"kind": "<resource>"`, and `check get` / `org get` now emit the full API object (instead of only display columns) so `syschecks <resource> get <id> -o yaml | syschecks apply -f -` works directly without edits. Note: only `get` emits `kind`; `create` and `update` outputs do not include `kind`.
- `check get -o json|yaml` omits secret fields (`auth_password`, `auth_bearer_token`, `db_password`, `ftp_password`, `http_headers`, `http_form_login_data`, `api_scenario_secrets`) by default so secrets are not printed to terminals or CI logs. Pass `--show-secrets` to include them.
- `check run --wait` exits with code `3` (completed without run correlation) when a newer result is observed while backend `run-now` does not yet return a run correlation token, rather than exiting `0`/`1`. CI scripts using `--wait` must parse stdout for the observed status (`UP`/`DOWN`).

### Enhancements
- `apply -f` accepts both single-object documents and legacy 1-element array documents for backwards compatibility. On `check` updates, any secret field that is null, a placeholder, or a map containing a null/placeholder entry is omitted whole so partial maps never wipe other stored keys; on `notification` updates, backend `"******"` masks and unset `null` values are passed through unchanged for `_unmask_config`, while non-backend placeholders on `SECRET_CONFIG_KEYS` are rewritten to `"******"`.
- `incident get` in default table mode renders a vertical `FIELD / VALUE` detail view instead of a wide horizontal table.
