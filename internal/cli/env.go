package cli

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"
	"github.com/systeampl/syschecks-cli/internal/clierr"
	"github.com/systeampl/syschecks-cli/internal/config"
	"github.com/systeampl/syschecks-cli/internal/output"
	"github.com/systeampl/syschecks-cli/internal/sdkclient"
	syschecks "github.com/systeampl/syschecks-go"
)

// cmdCtx bundles everything a leaf command needs: the SDK client, the
// output writer/format, and the resolved org — all derived from config
// resolution via cmdEnv.
type cmdCtx struct {
	Ctx        context.Context
	SDK        *syschecks.Client
	Out        io.Writer
	Format     string
	Quiet      bool
	NoColor    bool
	Org        string
	OrgFlagSet bool
}

// renderTable is output.Render with the colour decision applied: --no-color
// wins, and colour is only ever used when writing to a terminal.
func renderTable(w io.Writer, format string, quiet, noColor bool, t output.Table) error {
	return output.Render(w, format, quiet, t, output.WithColor(output.ShouldColor(w, noColor)))
}

// renderObject is renderTable with WithSingleObject(true), so single-resource
// commands emit a single JSON/YAML object rather than a 1-element array.
func renderObject(w io.Writer, format string, quiet, noColor bool, t output.Table) error {
	return output.Render(w, format, quiet, t,
		output.WithColor(output.ShouldColor(w, noColor)),
		output.WithSingleObject(true),
	)
}

// cmdEnv resolves config (flags -> context -> env -> token file), builds the
// SDK client, and returns a cmdCtx ready for a command's RunE. On resolution
// failure it returns a clierr.Config error (exit code 2).
func cmdEnv(cmd *cobra.Command) (*cmdCtx, error) {
	return buildCmdCtx(cmd, "")
}

// cmdEnvWithToken is like cmdEnv but forces tokenOverride as the resolved
// token, bypassing the usual env/flag/token-file precedence. auth login uses
// it to validate a candidate token via the SDK before it is ever persisted.
func cmdEnvWithToken(cmd *cobra.Command, tokenOverride string) (*cmdCtx, error) {
	return buildCmdCtx(cmd, tokenOverride)
}

func buildCmdCtx(cmd *cobra.Command, tokenOverride string) (*cmdCtx, error) {
	gf := globalsFrom(cmd)
	f, err := config.Load(config.Dir())
	if err != nil {
		return nil, clierr.Config("loading config: %v", err)
	}
	r, err := config.Resolve(f, config.Flags{
		Context: gf.Context, Org: gf.Org, APIURL: gf.APIURL, Token: gf.Token,
	}, os.Getenv)
	if err != nil {
		return nil, clierr.Config("%v", err)
	}
	if tokenOverride != "" {
		r.Token = tokenOverride
	} else if gf.Token != "" && os.Getenv("SYSCHECKS_TOKEN") != "" {
		fmt.Fprintln(cmd.ErrOrStderr(), "Note: SYSCHECKS_TOKEN is set and takes precedence over --token")
	}
	var sdk *syschecks.Client
	if gf.Verbose {
		sdk, err = sdkclient.NewVerbose(r, cmd.ErrOrStderr())
	} else {
		sdk, err = sdkclient.New(r)
	}
	if err != nil {
		return nil, clierr.Config("building client: %v", err)
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	return &cmdCtx{
		Ctx:        ctx,
		SDK:        sdk,
		Out:        cmd.OutOrStdout(),
		Format:     gf.Output,
		Quiet:      gf.Quiet,
		NoColor:    gf.NoColor,
		Org:        r.Org,
		OrgFlagSet: cmd.Flags().Changed("org"),
	}, nil
}
