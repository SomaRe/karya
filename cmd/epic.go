package cmd

import (
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/somare/karya/internal/domain"
	"github.com/somare/karya/internal/service"
	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(epicCmd)
	epicCmd.AddCommand(epicCreateCmd, epicUpdateCmd, epicListCmd, epicGetCmd, epicDeleteCmd)
	for _, command := range []*cobra.Command{epicCreateCmd, epicUpdateCmd, epicListCmd, epicGetCmd} {
		command.Flags().String("project", "", "Project key (overrides directory context)")
	}
	epicCreateCmd.Flags().String("slug", "", "Epic slug (default: derived from the name; fixed after creation)")
	epicCreateCmd.Flags().String("description", "", "Epic description: the goal and what finished means (markdown)")
	epicUpdateCmd.Flags().String("name", "", "Epic name (not allowed for misc)")
	epicUpdateCmd.Flags().String("description", "", "Epic description: the goal and what finished means (markdown)")
	epicUpdateCmd.Flags().String("status", "", "Epic status: open or done (done needs no open tickets; not allowed for misc)")
	epicListCmd.Flags().Bool("all", false, "Include done epics")
	epicListCmd.Flags().String("status", "", "Only epics with this status (open|done)")
	epicDeleteCmd.Flags().String("project", "", "Project key (overrides directory context)")
	epicDeleteCmd.Flags().Bool("yes", false, "Confirm deletion")
	epicDeleteCmd.MarkFlagRequired("yes")
}

var epicCmd = &cobra.Command{
	Use:   "epic",
	Short: "Manage epics",
}

var epicCreateCmd = &cobra.Command{
	Use:   "create <name>",
	Short: "Create an epic",
	Long: `Create an epic: a finite piece of related work in one project. Give it a
description stating the goal and what finished means. Every project already has
a built-in "misc" epic for small work that belongs to no larger effort.`,
	Example: `  karya epic create "Sync engine" --description "Goal: replay is ordered. Done when KARYA-42 and its children are closed."`,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}
		epic, err := svc.CreateEpic(commandContext(), flagString(cmd, "project"), args[0], flagString(cmd, "slug"), flagString(cmd, "description"))
		if err != nil {
			return err
		}
		return writeResource(cmd, epic, func() error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Created epic %s: %s\n", epic.Slug, epic.Name)
			return err
		})
	},
}

var epicUpdateCmd = &cobra.Command{
	Use:   "update <slug>",
	Short: "Change an epic's name, description or status",
	Long: `Change an epic. Only the flags you pass change. The slug never changes.
Marking an epic done is refused while any of its tickets is in backlog,
in-progress or review. A done epic takes no new tickets; reopen it with
--status open. The misc epic cannot be renamed or marked done.`,
	Example: `  karya epic update sync-engine --status done`,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		input := service.EpicUpdateInput{ProjectKey: flagString(cmd, "project"), Slug: args[0]}
		if cmd.Flags().Changed("name") {
			value := flagString(cmd, "name")
			input.Name = &value
		}
		if cmd.Flags().Changed("description") {
			value := flagString(cmd, "description")
			input.Description = &value
		}
		if cmd.Flags().Changed("status") {
			value := domain.EpicStatus(flagString(cmd, "status"))
			input.Status = &value
		}
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}
		epic, err := svc.UpdateEpic(commandContext(), input)
		if err != nil {
			return err
		}
		return writeResource(cmd, epic, func() error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Updated epic %s: %s (%s)\n", epic.Slug, epic.Name, epic.Status)
			return err
		})
	},
}

var epicListCmd = &cobra.Command{
	Use:   "list",
	Short: "List epics in a project (open ones by default)",
	Long: `List a project's epics with their status and ticket progress. Done epics
are hidden unless you pass --all or --status done.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		project, err := cmd.Flags().GetString("project")
		if err != nil {
			return err
		}
		all, err := cmd.Flags().GetBool("all")
		if err != nil {
			return err
		}
		status := domain.EpicStatus(flagString(cmd, "status"))
		if status != "" && !status.Valid() {
			return fmt.Errorf("invalid epic status %q: use open or done", status)
		}
		if all && status != "" {
			return fmt.Errorf("--all and --status cannot be combined")
		}
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}
		epics, err := svc.ListEpics(commandContext(), project)
		if err != nil {
			return err
		}
		epics = filterEpics(epics, status, all)
		return writeResource(cmd, epics, func() error {
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "SLUG\tNAME\tSTATUS\tDONE\tOPEN\tCANCELLED\tTOTAL")
			for _, epic := range epics {
				fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\t%d\t%d\n", epic.Slug, epic.Name, epic.Status, epic.Progress.Done, epic.Progress.Open, epic.Progress.Cancelled, epic.Progress.Total)
			}
			return w.Flush()
		})
	},
}

var epicGetCmd = &cobra.Command{
	Use:   "get <slug>",
	Short: "Get an epic",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		project, err := cmd.Flags().GetString("project")
		if err != nil {
			return err
		}
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}
		epic, err := svc.GetEpic(commandContext(), project, args[0])
		if err != nil {
			return err
		}
		return writeResource(cmd, epic, func() error {
			out := cmd.OutOrStdout()
			p := epic.Progress
			fmt.Fprintf(out, "Epic:     %s\nSlug:     %s\nStatus:   %s\n", epic.Name, epic.Slug, epic.Status)
			fmt.Fprintf(out, "Progress: %d done, %d open, %d cancelled (%d tickets)\n", p.Done, p.Open, p.Cancelled, p.Total)
			if strings.TrimSpace(epic.Description) != "" {
				fmt.Fprintf(out, "\n%s\n", epic.Description)
			}
			return nil
		})
	},
}

var epicDeleteCmd = &cobra.Command{
	Use:   "delete <slug>",
	Short: "Delete an epic",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		project, err := cmd.Flags().GetString("project")
		if err != nil {
			return err
		}
		yes, err := cmd.Flags().GetBool("yes")
		if err != nil {
			return err
		}
		if !yes {
			return fmt.Errorf("--yes must be true")
		}
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}
		epic, err := svc.GetEpic(commandContext(), project, args[0])
		if err != nil {
			return err
		}
		if err := svc.DeleteEpic(commandContext(), project, epic.Slug); err != nil {
			return err
		}
		return writeDeleted(cmd, epic.Slug)
	},
}

// filterEpics keeps the epics with the given status. With no status it keeps
// the open ones, or every epic when all is set.
func filterEpics(epics []domain.Epic, status domain.EpicStatus, all bool) []domain.Epic {
	if all {
		return epics
	}
	if status == "" {
		status = domain.EpicStatusOpen
	}
	kept := make([]domain.Epic, 0, len(epics))
	for _, epic := range epics {
		if epic.Status == status {
			kept = append(kept, epic)
		}
	}
	return kept
}
