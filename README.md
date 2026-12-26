# syschecks

`syschecks` is an operational command-line client for [SysChecks](https://github.com/systeampl) monitoring: full CRUD over organizations, projects, checks, teams, services, on-call schedules, escalation policies, maintenance windows, playbooks, status pages, lifecycle watches, contact methods and integration keys, plus incident/agent actions and notification channels, plus client-side HTTP/DNS/TLS diagnostics — all from the terminal, scriptable in CI.

It is built on the [`syschecks-go`](https://github.com/systeampl/syschecks-go) SDK, which is the shared client underneath the CLI and (eventually) the Terraform/Ansible/Pulumi/Salt providers.

## Install

### curl (prebuilt binary)

Download the archive for your platform from the [Releases](https://github.com/systeampl/syschecks-cli/releases) page and place the `syschecks` binary on your `PATH`, e.g.:

```bash
curl -sL https://github.com/systeampl/syschecks-cli/releases/latest/download/syschecks_<version>_linux_amd64.tar.gz \
  | tar -xz syschecks
sudo mv syschecks /usr/local/bin/
```

### Homebrew

```bash
brew install systeampl/tap/syschecks
```

macOS and Linux, Intel and ARM. The formula lives in [systeampl/homebrew-tap](https://github.com/systeampl/homebrew-tap).

### Go install

```bash
go install github.com/systeampl/syschecks-cli@latest
```

## Authentication

`syschecks` authenticates with a Personal Access Token (PAT). Either:

- export `SYSCHECKS_TOKEN` in the environment (preferred for CI), or
- store one under a named context:

```bash
syschecks auth login --with-token          # reads the token from stdin
syschecks auth login --with-token <token>  # or pass it as an argument
syschecks auth whoami
syschecks auth logout
```

Tokens are written to `$XDG_CONFIG_HOME/syschecks/token-<context>` (or `~/.config/syschecks/...`) with `0600` permissions and are never printed to stdout/stderr.

### Config contexts

`syschecks` uses kubectl-style named contexts (`~/.config/syschecks/config.yaml`) to hold an API URL and organization per environment:

```bash
syschecks config set-context prod --api-url https://syschecks.com --org acme
syschecks config use-context prod
syschecks config get-contexts
syschecks config current-context
```

Resolution precedence for a given invocation (each field resolves independently — see `internal/config/resolve.go`):

| Field     | Precedence (highest first)                                     |
|-----------|------------------------------------------------------------------|
| token     | `SYSCHECKS_TOKEN` env > `--token` flag > active context's token file |
| api_url   | `--api-url` flag > active context > `SYSCHECKS_API_URL` env       |
| org       | `--org` flag > active context                                     |

Note the token is the one field where the environment variable wins over the flag — this lets a CI job's `SYSCHECKS_TOKEN` env override a stray `--token` in a shared script without editing it.

## Commands

```
syschecks version
syschecks completion {bash|zsh|fish|powershell}

syschecks auth login --with-token [<token>]
syschecks auth logout
syschecks auth whoami

syschecks config set-context <name> --api-url <url> --org <org>
syschecks config use-context <name>
syschecks config get-contexts
syschecks config current-context

syschecks probe http <url> [--save --project <id> [--interval <dur>]] [--timeout <dur>]
syschecks probe dns <host> [--timeout <dur>]
syschecks probe tls <host[:port]> [--timeout <dur>]

syschecks verify [url] [--url <url>] [--expect-status <code>] [--expect-json <gojq-expr>] [--timeout <dur>]
```

Global flags (available on every command): `-o, --output table|json|yaml`, `-q, --quiet`, `--no-color`, `--context`, `--org`, `--api-url`, `--token`, `--verbose`.

### CRUD resources (v0.2)

Every resource below follows the same shape:

```
syschecks <resource> list
syschecks <resource> get <id>
syschecks <resource> create [--<field> <value> ...] [-f <file.yaml>]
syschecks <resource> update <id> [--<field> <value> ...] [-f <file.yaml>]
syschecks <resource> delete <id> [--yes]
```

Only the subcommands the SysChecks API actually exposes for that resource are generated — there is never a leaf that would just fail on the wire. `--<field>` flags exist for every flat scalar field of that resource's create/update payload (run `syschecks <resource> create --help` for the full flag list — `check create` alone has ~70, one per check-type setting); nested/array fields (HTTP headers, escalation steps, rotation members, DNS expected IPs, ...) have no flag and are `-f`-only. `create`/`update` accept `--field` flags and/or `-f <file>` together: the file supplies a base document, then any flag that was actually passed overrides the same key — see [Hybrid input](#hybrid-input-flags--f) below.

| resource | list | get | create | update | delete | org scope | notes |
|---|---|---|---|---|---|---|---|
| `org` | ✓ | ✓ (id or slug) | ✓ | ✓ | ✓ | none | `org get <id\|slug>` |
| `project` | ✓ | ✓ | ✓ | ✓ | ✓ | required `--org` | |
| `check` | ✓ | ✓ (by id or name) | ✓ | ✓ | ✓ | optional `--org` | plus `run`/`pause`/`resume`/`test-alert` (below) |
| `notification` | ✓ | ✓ | ✓ | ✓ | ✓ | optional `--org` | plus `test` (below) |
| `team` | ✓ | ✓ | ✓ | ✓ | ✓ | required `--org` | |
| `service` | ✓ | ✓ | ✓ | ✓ | ✓ | required `--org` | `list` shows extra `health_status`/`checks_count` columns |
| `oncall-schedule` | ✓ | ✓ | ✓ | ✓ | ✓ | required `--org` | rotations are `-f`-only |
| `escalation-policy` | ✓ | ✓ | ✓ | ✓ | ✓ | required `--org` | steps are `-f`-only |
| `maintenance-window` | ✓ | ✓ | ✓ | ✓ | ✓ | optional `--org` | |
| `playbook` | ✓ | ✓ | ✓ | ✓ | ✓ | required `--org` | steps are `-f`-only |
| `status-page` | ✓ | ✓ | ✓ | ✓ | ✓ | optional `--org` (`list` only) | `create` does not support `--org` yet |
| `lifecycle-watch` | ✓ | ✓ | ✓ (upsert) | – | ✓ | required `--org` | **no update**: `create` is an idempotent upsert keyed by `--vendor`/`--resource-type`/`--resource-id` — run it again with the same key to change notification settings |
| `contact-method` | ✓ | – | ✓ | ✓ | ✓ | none | **no get**: the API has no single-contact-method lookup |
| `integration-key` | ✓ | – | ✓ | – | ✓ (revoke) | required `--org` | **no get/update**: create-then-revoke only |

### `generate` (Terraform/OpenTofu, read-only)

```
syschecks generate terraform --org <org> [--type check,notification-channel,team] [--project <id>] [--check <id>,...] --out ./iac/
syschecks generate opentofu  --org <org> [--type check,notification-channel,team] [--project <id>] [--check <id>,...] --out ./iac/
```

`generate` reads your live SysChecks account and writes out HCL that reproduces it, for adopting existing resources into Terraform or OpenTofu instead of hand-writing config. `terraform` and `opentofu` are two names for the exact same generator — the `systeampl/systeam` provider source resolves on both registries, and the two subcommands share one renderer, so their output is byte-identical (`terraform` writes Terraform-flavored HCL that OpenTofu reads natively; the `opentofu` alias exists purely so the command you run matches the tool you're about to invoke).

It only ever calls the read (`list`/`get`) side of the API — it never creates, updates, or deletes anything, so it's always safe to point at a live account.

Scope flags:

- `--type check,notification-channel,team` — limit which resource kinds to generate (default: all three; Phase 1 covers just these — more resource types are planned)
- `--project <id>` — limit generated checks to one project (no-op for `notification-channel`/`team`, which aren't project-scoped)
- `--check <id>,<id>,...` — limit generation to specific check ids

`--out <dir>` is required and is created if missing. It's populated with:

| file | contents |
|---|---|
| `provider.tf` | the fixed `terraform { required_providers { systeam = ... } }` + `provider "systeam" {}` block |
| `checks.tf` / `notification_channels.tf` / `teams.tf` | one `resource` block per live resource of that kind (only written if `--type` selected that kind and it produced at least one) |
| `imports.tf` | one `import { to = ..., id = ... }` block per generated resource, binding it to its live id |
| `variables.tf` | one `sensitive = true` `variable` declaration per secret field that was redacted out of the resource blocks above (only written if at least one secret was found) |

**Secrets are never inlined.** Any attribute the provider marks sensitive (e.g. a notification channel's webhook URL) is emitted as a reference to a `sensitive` variable in `variables.tf` instead of its live plaintext value — the plaintext itself is never written to disk. Supply the real values via `TF_VAR_<name>` (or your usual `terraform`/`tofu` var-passing mechanism) before running `plan`/`apply`; `generate` prints a `WARNING` listing every variable name it expects you to set.

The `import` blocks are what let `terraform plan` / `tofu plan` adopt the existing resources instead of proposing to recreate them — the goal is a no-op plan on the first run once the sensitive variables are set. If the plan isn't a no-op, treat it the same as any other Terraform drift: adjust the generated HCL (or the live resource) until it converges.

### `apply -f` (declarative, multi-doc)

```
syschecks apply -f <file.yaml>
syschecks apply -f -   # read the document(s) from stdin
```

`apply` accepts one or more YAML/JSON documents separated by a line containing exactly `---`. Each document must carry a `kind: <resource>` field (one of the resource names above); a document with an `id` is routed to that resource's `update`, one without is routed to `create`. By default `apply` prints one summary line per document (`<kind>/<id> created|updated (<name>)`); pass `-q` for bare IDs or `-o json`/`-o yaml` for structured output. `-f -` reads from stdin instead of a file, and `<resource> get -o yaml` emits a single object carrying `kind: <resource>`, so `syschecks <resource> get <id> -o yaml | syschecks apply -f -` round-trips directly without manual edits (see `internal/cli/roundtrip_test.go`). `check get` omits secret fields by default (use `--show-secrets` to include them; `http_headers` values are always `********` because the API masks them), and `apply` strips null/redacted placeholders on update so server-side secrets are preserved.

Example (note that `email` notification channel `config.recipients` is a comma-separated string):

```yaml
kind: notification
name: Ops Email
channel_type: email
config:
  recipients: "ops@example.com,oncall@example.com"
---
kind: notification
name: Ops Slack
channel_type: slack
config:
  webhook_url: "https://hooks.slack.com/services/T00/B00/XXX"
---
kind: check
id: 42
url: https://example.com/health
---
kind: team
name: platform
```

### Hybrid input: flags + `-f`

`create`/`update` build their request body by loading `-f <file>` (if given) as the base document, then overlaying any `--field` flag that was actually passed on the command line — flags win over the file, and a field present only in the file still satisfies a `create`-time required field. This lets a script keep the bulk of a resource's config in a checked-in YAML file while overriding one value per invocation:

```
syschecks check update 42 -f check.yaml --interval 30
```

### Non-CRUD actions

```
syschecks check run <id|name> [--wait] [--timeout <dur>]   # alias: checks run-now
syschecks check pause <id|name>
syschecks check resume <id|name>
syschecks check test-alert <id|name>

syschecks notification test <id>

syschecks incident list [--status <status>]
syschecks incident get <check_id> <log_id>
syschecks incident acknowledge <check_id> <log_id> [--note <text>]   # alias: ack
syschecks incident resolve <check_id> <log_id>

syschecks postmortem list [--status draft|in_review|published]
syschecks postmortem get <id>
syschecks postmortem export <id> [--as md|pdf] [--audience internal|customer] [--file <path>]
syschecks postmortem publish <id> --status-page <page_id> [--notify-subscribers]
syschecks postmortem unpublish <id> --status-page <page_id>
syschecks action-item list [--status open|in_progress|done] [--postmortem <id>]
syschecks action-item jira <id> --channel <channel_id>   # Create a Jira ticket

syschecks agent list
syschecks agent token
syschecks agent delete <agent_id>   # alias: rm
```

### Run Now

`check run` (alias `run-now`; the `check` command also answers to `checks`) runs a check immediately through `POST /api/checks/{id}/run-now`:

```
$ syschecks checks run-now 42
run_id                                check_id  status  locations
0b6f2a3e-7d1c-4c8e-9a51-2f4d1e0c9b77  42        queued  5

$ syschecks checks run-now 42 --wait --timeout 4m
run_id                                check_id  status     result  response_time_ms  locations  detail
0b6f2a3e-7d1c-4c8e-9a51-2f4d1e0c9b77  42        succeeded  UP      120               5          -
Note: first result of 5 locations; the others report on the check within about a minute.
```

- `--wait` polls `GET /api/checks/{id}/runs/{run_id}` every 3 s until the run is `succeeded`, `failed` or `timeout`. The result belongs to this run (the run id correlates it), not to an overlapping scheduled probe.
- `locations` is set for checks run by geo locations or private agents: the API reports the first location's result for the run; the other locations update the check within about a minute.
- `--timeout` (default `4m`) bounds the whole wait including HTTP calls; the server itself times a run out after 3 minutes.
- `-o json` / `-o yaml` print the full run object (`requested_at`, `finished_at`, `check_log_id`, ...); `-q` prints the run id.
- The API refuses a run with HTTP 429 while the check is cooling down (its plan's minimum interval; at least 60 s for checks run on agents), while a previous run is pending, and past 5 requests a minute per user or 30 a minute per organization. The CLI prints the server's message (which says "Try again in N seconds"; the CLI adds `(try again in N s)` from `Retry-After` only when it does not) and exits `4`; with `-o json` the error object carries `retry_after` (seconds).
- Heartbeat and paused checks cannot be run (exit `2` with the API's message).

Incidents are addressed by the `(check_id, log_id)` pair the API uses, not a single id, so they don't fit the generic CRUD factory. Agents have no `create`/`get`: they self-register against the API using the token `agent token` mints, and there is no single-agent lookup endpoint.

## Output and exit codes

Every command renders through the same output layer, selected with `-o`/`--output`:

- `table` (default) — tab-aligned columns; check/incident statuses are colour-coded when stdout is a terminal, off under `--no-color` or when piped
- `json` — the row set as a JSON array, `[]` when empty
- `yaml` — the row set as YAML
- `-q`/`--quiet` — only the first column (typically an id or name), one per line, for shell scripting

Exit codes follow a fixed contract so `syschecks` composes cleanly in CI:

| Code | Meaning |
|------|---------|
| `0`  | success |
| `1`  | an assertion/check failed on its own terms (e.g. `verify` got the wrong status, `check run --wait` finished with the check DOWN or DEGRADED) |
| `2`  | everything else: config, auth, API, timeout, or usage errors (including a run that failed or timed out without a result) |
| `3`  | retired: `check run --wait` used it before `run-now` returned a run id to correlate the result |
| `4`  | refused with HTTP 429 (cooldown, pending run or rate limit): retry after the printed number of seconds |

## `probe` and `verify` are client-side

Every client-side command is bounded by `--timeout` (30s by default), so an unresponsive target fails the job instead of hanging it.

`syschecks probe {http,dns,tls}` and `syschecks verify` talk directly to the target you point them at (via `net/http`, `net`, `crypto/tls`) — they do **not** go through the SysChecks API and need no configured context or token. `probe http --save` is the one exception: it uses the SDK to persist the probed URL as a monitored check, which does require a resolved context/token and `--project <id>`.

## Learn more

[SysChecks](https://syschecks.com) is uptime monitoring, status pages and on-call in one platform.

- [SysChecks CLI documentation](https://syschecks.com/docs/cli)
- [API reference](https://syschecks.com/docs/api)
- [Uptime and API monitoring from 17 locations](https://syschecks.com/features/multi-location-monitoring)
- [Status pages](https://syschecks.com/features/status-pages)
- [On-call, escalations and incident management](https://syschecks.com/features/incident-management)
- [SLA / SLO reporting](https://syschecks.com/docs/sla-slo)
- [AI model deprecation and shutdown dates](https://syschecks.com/ai-model-shutdowns)
- [Pricing](https://syschecks.com/pricing)

## Development

```bash
go build ./...
go test ./...
go vet ./...
gofmt -l .
```

A smoke end-to-end script against a local dev backend lives at `test/smoke_test.sh` (see `docs/LOCAL_DEV.md` for bringing that backend up):

```bash
SYSCHECKS_TOKEN=<a local PAT> bash test/smoke_test.sh
```
