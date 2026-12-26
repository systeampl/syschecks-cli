package cli

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/systeampl/syschecks-cli/internal/clierr"
	"github.com/systeampl/syschecks-cli/internal/output"
	"github.com/systeampl/syschecks-go/models"
)

const postmortemPageSize = 200

func newPostmortemCmd() *cobra.Command {
	c := &cobra.Command{Use: "postmortem", Aliases: []string{"postmortems"}, Short: "Postmortems"}
	c.AddCommand(newPostmortemListCmd(), newPostmortemGetCmd(), newPostmortemExportCmd(),
		newPostmortemPublishCmd(), newPostmortemUnpublishCmd())
	return c
}

func newActionItemCmd() *cobra.Command {
	c := &cobra.Command{Use: "action-item", Aliases: []string{"action-items"}, Short: "Action items of postmortems"}
	c.AddCommand(newActionItemListCmd(), newActionItemJiraCmd())
	return c
}

// orgAndID resolves the environment, the organization and the numeric id argument.
func orgAndID(cmd *cobra.Command, arg, what string) (env *cmdCtx, orgID, id int, err error) {
	if env, err = cmdEnv(cmd); err != nil {
		return nil, 0, 0, err
	}
	if id, err = strconv.Atoi(arg); err != nil {
		return nil, 0, 0, clierr.Config("invalid %s id %q: %v", what, arg, err)
	}
	if orgID, err = resolveOrgID(cmd, env); err != nil {
		return nil, 0, 0, err
	}
	return env, orgID, id, nil
}

// checkChoice rejects a value the API would ignore or refuse.
func checkChoice(flag, value string, allowed ...string) error {
	if slices.Contains(allowed, value) {
		return nil
	}
	return clierr.Config("invalid --%s %q: use one of: %s", flag, value, strings.TrimPrefix(strings.Join(allowed, ", "), ", "))
}

// allPages calls fetch until a page is not full.
func allPages(key string, fetch func(page int) (json.RawMessage, error)) ([]map[string]any, error) {
	var all []map[string]any
	for page := 0; ; page++ {
		raw, err := fetch(page)
		if err != nil {
			return nil, err
		}
		items, err := extractItems(raw, key)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		if len(items) < postmortemPageSize {
			return all, nil
		}
	}
}

func renderColumns(env *cmdCtx, cols []string, items []map[string]any) error {
	rows := make([]output.Row, 0, len(items))
	for _, item := range items {
		row := output.Row{}
		for _, col := range cols {
			row[col] = item[col]
		}
		rows = append(rows, row)
	}
	return renderTable(env.Out, env.Format, env.Quiet, env.NoColor, output.Table{Cols: cols, Rows: rows})
}

func newPostmortemListCmd() *cobra.Command {
	var status string
	c := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List postmortems",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := cmdEnv(cmd)
			if err != nil {
				return err
			}
			if err := checkChoice("status", status, "", "draft", "in_review", "published"); err != nil {
				return err
			}
			orgID, err := resolveOrgID(cmd, env)
			if err != nil {
				return err
			}
			items, err := allPages("postmortems", func(page int) (json.RawMessage, error) {
				params := &models.ListPostmortemsParams{Limit: intPtr(postmortemPageSize), Offset: intPtr(page * postmortemPageSize)}
				if status != "" {
					params.Status = &status
				}
				return env.SDK.Postmortems.ListPostmortems(cmd.Context(), orgID, params)
			})
			if err != nil {
				return clierr.Config("listing postmortems: %v", err)
			}
			return renderColumns(env, []string{"id", "title", "status", "created_at"}, items)
		},
	}
	c.Flags().StringVar(&status, "status", "", "filter by status: draft, in_review or published")
	return c
}

func newPostmortemGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>",
		Short: "Show a postmortem (use -o json or -o yaml for the whole text)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			env, orgID, id, err := orgAndID(cmd, args[0], "postmortem")
			if err != nil {
				return err
			}
			raw, err := env.SDK.Postmortems.GetPostmortem(cmd.Context(), orgID, id)
			if err != nil {
				return clierr.Config("getting postmortem %d: %v", id, err)
			}
			if env.Format != "" && env.Format != "table" {
				return renderRawObject(env, raw)
			}
			var item map[string]any
			if err := json.Unmarshal(raw, &item); err != nil {
				return clierr.Config("decoding postmortem %d: %v", id, err)
			}
			return renderColumns(env, []string{"id", "title", "status", "created_at"}, []map[string]any{item})
		},
	}
}

func newPostmortemExportCmd() *cobra.Command {
	var as, audience, file string
	c := &cobra.Command{
		Use:   "export <id>",
		Short: "Export a postmortem as Markdown or PDF",
		Long: "Export a postmortem as Markdown or PDF, to standard output or to a file.\n\n" +
			"The customer version has no names, notes, SLO, lessons learned or action items.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkChoice("as", as, "md", "pdf"); err != nil {
				return err
			}
			if err := checkChoice("audience", audience, "internal", "customer"); err != nil {
				return err
			}
			env, orgID, id, err := orgAndID(cmd, args[0], "postmortem")
			if err != nil {
				return err
			}
			if out, ok := env.Out.(*os.File); ok && as == "pdf" && file == "" && isTerminalFile(out) {
				return clierr.Config("a PDF does not go to a terminal: pass --file <path>")
			}
			forWhom := models.ExportPostmortemParamsAudience(audience)
			content, err := env.SDK.Postmortems.ExportPostmortem(cmd.Context(), orgID, id,
				&models.ExportPostmortemParams{Format: as, Audience: &forWhom})
			if err != nil {
				return clierr.Config("exporting postmortem %d: %v", id, err)
			}
			if file == "" {
				_, err = env.Out.Write(content)
			} else {
				err = os.WriteFile(file, content, 0o600)
			}
			if err != nil {
				return clierr.Config("writing the export: %v", err)
			}
			return nil
		},
	}
	c.Flags().StringVar(&as, "as", "md", "file type: md or pdf")
	c.Flags().StringVar(&audience, "audience", "internal", "version: internal or customer")
	c.Flags().StringVar(&file, "file", "", "write to this file instead of standard output")
	return c
}

func newPostmortemPublishCmd() *cobra.Command {
	var pageID int
	var notify bool
	c := &cobra.Command{
		Use:   "publish <id>",
		Short: "Show the customer version of a published postmortem on a status page",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			env, orgID, id, err := orgAndID(cmd, args[0], "postmortem")
			if err != nil {
				return err
			}
			raw, err := env.SDK.Postmortems.PublishOnStatusPage(cmd.Context(), orgID, id, pageID,
				models.PublishRequest{NotifySubscribers: &notify})
			if err != nil {
				return clierr.Config("publishing postmortem %d on status page %d: %v", id, pageID, err)
			}
			return renderRawObject(env, raw)
		},
	}
	c.Flags().IntVar(&pageID, "status-page", 0, "id of the status page (required)")
	c.Flags().BoolVar(&notify, "notify-subscribers", false, "tell the subscribers of the status page")
	_ = c.MarkFlagRequired("status-page")
	return c
}

func newPostmortemUnpublishCmd() *cobra.Command {
	var pageID int
	c := &cobra.Command{
		Use:   "unpublish <id>",
		Short: "Remove a postmortem from a status page",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			env, orgID, id, err := orgAndID(cmd, args[0], "postmortem")
			if err != nil {
				return err
			}
			if _, err := env.SDK.Postmortems.RemoveFromStatusPage(cmd.Context(), orgID, id, pageID); err != nil {
				return clierr.Config("removing postmortem %d from status page %d: %v", id, pageID, err)
			}
			return renderRawObject(env, json.RawMessage(`{}`))
		},
	}
	c.Flags().IntVar(&pageID, "status-page", 0, "id of the status page (required)")
	_ = c.MarkFlagRequired("status-page")
	return c
}

func newActionItemListCmd() *cobra.Command {
	var status string
	var postmortemID int
	c := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List action items",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			env, err := cmdEnv(cmd)
			if err != nil {
				return err
			}
			if err := checkChoice("status", status, "", "open", "in_progress", "done"); err != nil {
				return err
			}
			orgID, err := resolveOrgID(cmd, env)
			if err != nil {
				return err
			}
			items, err := allPages("items", func(page int) (json.RawMessage, error) {
				params := &models.ListActionItemsParams{PerPage: intPtr(postmortemPageSize), Page: intPtr(page + 1)}
				if status != "" {
					params.Status = &status
				}
				if cmd.Flags().Changed("postmortem") {
					params.PostmortemId = &postmortemID
				}
				return env.SDK.ActionItems.ListActionItems(cmd.Context(), orgID, params)
			})
			if err != nil {
				return clierr.Config("listing action items: %v", err)
			}
			return renderColumns(env, []string{"id", "postmortem_id", "text", "status", "priority", "due_date", "jira_key"}, items)
		},
	}
	c.Flags().StringVar(&status, "status", "", "filter by status: open, in_progress or done")
	c.Flags().IntVar(&postmortemID, "postmortem", 0, "filter by postmortem id")
	return c
}

func newActionItemJiraCmd() *cobra.Command {
	var channelID int
	c := &cobra.Command{
		Use:   "jira <id>",
		Short: "Create a Jira ticket from an action item",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			env, orgID, id, err := orgAndID(cmd, args[0], "action item")
			if err != nil {
				return err
			}
			raw, err := env.SDK.ActionItems.CreateJiraTicket(cmd.Context(), orgID, id, models.JiraTicketCreate{ChannelId: channelID})
			if err != nil {
				return clierr.Config("creating a Jira ticket for action item %d: %v", id, err)
			}
			return renderRawObject(env, raw)
		},
	}
	c.Flags().IntVar(&channelID, "channel", 0, "id of the Jira notification channel (required)")
	_ = c.MarkFlagRequired("channel")
	return c
}
