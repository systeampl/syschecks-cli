package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/systeampl/syschecks-cli/internal/buildinfo"
	"github.com/systeampl/syschecks-cli/internal/output"
)

type ctxKey int

const globalsKey ctxKey = 0

func withGlobals(ctx context.Context, gf *GlobalFlags) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, globalsKey, gf)
}

func globalsFrom(cmd *cobra.Command) *GlobalFlags {
	if v, ok := cmd.Context().Value(globalsKey).(*GlobalFlags); ok {
		return v
	}
	return &GlobalFlags{Output: "table"}
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the CLI version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			gf := globalsFrom(cmd)
			if gf.Output == "json" || gf.Output == "yaml" {
				return renderObject(cmd.OutOrStdout(), gf.Output, gf.Quiet, gf.NoColor, output.Table{
					Cols: []string{"version"},
					Rows: []output.Row{{"version": buildinfo.Version}},
				})
			}
			if gf.Quiet {
				fmt.Fprintln(cmd.OutOrStdout(), buildinfo.Version)
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "syschecks %s\n", buildinfo.Version)
			return nil
		},
	}
}
