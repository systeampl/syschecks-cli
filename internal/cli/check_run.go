package cli

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/systeampl/syschecks-cli/internal/clierr"
	syschecks "github.com/systeampl/syschecks-go"
	"github.com/systeampl/syschecks-go/models"
)

// checkRunPollInterval is how often `check run --wait` polls the run. The run
// status endpoint allows 30 requests a minute. Var (not const) so tests can
// shrink it.
var checkRunPollInterval = syschecks.DefaultRunPollInterval

var (
	checkRunCols     = []string{"run_id", "check_id", "status", "locations"}
	checkRunWaitCols = []string{"run_id", "check_id", "status", "result", "response_time_ms", "locations", "detail"}
)

// newCheckRunCmd is `check run <id|name>` (alias `run-now`): POST
// /api/checks/{id}/run-now, and with --wait poll GET
// /api/checks/{id}/runs/{run_id} until the run is succeeded, failed or
// timeout.
func newCheckRunCmd() *cobra.Command {
	var wait bool
	var timeout time.Duration
	c := &cobra.Command{
		Use:     "run <id|name>",
		Aliases: []string{"run-now"},
		Short:   "Run a check now (Run Now); --wait for its result",
		Long: `Run a check now (POST /api/checks/{id}/run-now).

Without --wait it prints the queued run. With --wait it polls that run until it
is succeeded, failed or timeout and prints its result. For a check run by geo
locations or private agents, the result is the first location's; the other
locations report on the check within about a minute.

Exit codes: 0 queued, or the run succeeded and the check is UP; 1 the run
succeeded and the check is DOWN or DEGRADED; 2 the run failed or timed out, no
result within --timeout, or any other error; 4 refused with HTTP 429 (the
check is cooling down, a previous run is still pending, or the per-user or
per-organization Run Now limit was hit): retry after the printed number of
seconds.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			env, err := cmdEnv(cmd)
			if err != nil {
				return err
			}
			id, err := resolveCheckID(cmd, env, args[0])
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if wait {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, timeout)
				defer cancel()
			}
			started, err := env.SDK.Checks.RunCheckNow(ctx, id)
			if err != nil {
				return runNowError(id, err)
			}
			if !wait {
				return renderOne(env, checkRunCols, startedRow(started))
			}
			if started.RunId == "" {
				return clierr.Config("check %d: the API returned no run id to wait for", id)
			}
			run, err := env.SDK.Checks.WaitForCheckRun(ctx, id, started.RunId,
				&syschecks.RunWaitOptions{Timeout: timeout, PollInterval: checkRunPollInterval})
			if err != nil {
				if errors.Is(err, syschecks.ErrRunWaitTimeout) || ctx.Err() != nil {
					last := "queued"
					if run != nil {
						last = string(run.Status)
					}
					return clierr.Config("check %d: run %s has no result within %s (last status %s); the check keeps running on its schedule", id, started.RunId, timeout, last)
				}
				return clierr.Config("check %d: polling run %s: %v", id, started.RunId, err)
			}
			if err := renderOne(env, checkRunWaitCols, finishedRow(run, started.Locations)); err != nil {
				return err
			}
			if started.Locations != nil && (env.Format == "" || env.Format == "table") && !env.Quiet {
				fmt.Fprintf(cmd.ErrOrStderr(), "Note: first result of %d locations; the others report on the check within about a minute.\n", *started.Locations)
			}
			return runOutcome(id, run)
		},
	}
	c.Flags().BoolVar(&wait, "wait", false, "wait for the run's result")
	c.Flags().DurationVar(&timeout, "timeout", syschecks.DefaultRunWaitTimeout, "max time to wait with --wait (bounds HTTP calls and polling; the server times a run out after 3 minutes)")
	return c
}

// runNowError maps a run-now failure: HTTP 429 -> exit 4 with the wait.
func runNowError(id int, err error) error {
	var apiErr *syschecks.Error
	if errors.As(err, &apiErr) && apiErr.RateLimited() {
		detail := apiErr.Detail()
		if detail == "" {
			detail = "rate limited"
		}
		secs := int(apiErr.RetryAfter.Round(time.Second) / time.Second)
		if secs > 0 {
			return clierr.RateLimited(apiErr.RetryAfter, "run-now refused for check %d: %s (try again in %d s)", id, detail, secs)
		}
		return clierr.RateLimited(0, "run-now refused for check %d: %s", id, detail)
	}
	return clierr.Config("running check %d: %v", id, err)
}

// runOutcome maps a terminal run to the exit contract.
func runOutcome(id int, run *models.CheckRunResponse) error {
	switch run.Status {
	case models.CheckRunResponseStatusSucceeded:
		status := ""
		if run.Result != nil {
			status = strings.ToUpper(run.Result.Status)
		}
		if status == "UP" {
			return nil
		}
		return clierr.Fail("check %d is %s", id, status)
	default:
		return clierr.Config("check %d: run %s %s: %s", id, run.RunId, run.Status, deref(run.Error))
	}
}

func startedRow(r *models.CheckRunNowResponse) map[string]any {
	row := map[string]any{
		"run_id": r.RunId, "check_id": r.CheckId, "check_type": r.CheckType, "status": string(r.Status),
		"requested_at": r.RequestedAt, "deadline_at": r.DeadlineAt, "locations": nil,
	}
	if r.Locations != nil {
		row["locations"] = *r.Locations
	}
	return row
}

func finishedRow(r *models.CheckRunResponse, locations *int) map[string]any {
	row := map[string]any{
		"run_id": r.RunId, "check_id": r.CheckId, "status": string(r.Status),
		"requested_at": r.RequestedAt, "started_at": optString(r.StartedAt), "finished_at": optString(r.FinishedAt),
		"deadline_at": r.DeadlineAt, "result": nil, "response_time_ms": nil, "locations": nil, "detail": optString(r.Error),
	}
	if locations != nil {
		row["locations"] = *locations
	}
	if r.Result != nil {
		row["result"] = strings.ToUpper(r.Result.Status)
		if r.Result.ResponseTimeMs != nil {
			row["response_time_ms"] = *r.Result.ResponseTimeMs
		}
		if r.Result.Message != nil {
			row["detail"] = *r.Result.Message
		}
		if r.Result.CheckLogId != nil {
			row["check_log_id"] = *r.Result.CheckLogId
		}
	}
	return row
}

// optString is a *string as a JSON-friendly value: its string, or nil.
func optString(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}
