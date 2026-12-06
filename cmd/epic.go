package cmd

import (
	"fmt"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

var (
	epicCreateProject string
	epicCreateSlug    string
)

func init() {
	rootCmd.AddCommand(epicCmd)
	epicCmd.AddCommand(epicCreateCmd, epicListCmd, epicGetCmd, epicDeleteCmd)
	epicCreateCmd.Flags().StringVar(&epicCreateProject, "project", "", "Project key (overrides directory context)")
	epicCreateCmd.Flags().StringVar(&epicCreateSlug, "slug", "", "Epic slug")
	epicListCmd.Flags().String("project", "", "Project key (overrides directory context)")
	epicGetCmd.Flags().String("project", "", "Project key (overrides directory context)")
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
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}
		epic, err := svc.CreateEpic(commandContext(), epicCreateProject, args[0], epicCreateSlug, "")
		if err != nil {
			return err
		}
		return writeResource(cmd, epic, func() error {
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "Created epic %s: %s\n", epic.Slug, epic.Name)
			return err
		})
	},
}

var epicListCmd = &cobra.Command{
	Use:   "list",
	Short: "List epics in a project",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		project, err := cmd.Flags().GetString("project")
		if err != nil {
			return err
		}
		svc, err := serviceFor(cmd)
		if err != nil {
			return err
		}
		epics, err := svc.ListEpics(commandContext(), project)
		if err != nil {
			return err
		}
		return writeResource(cmd, epics, func() error {
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "SLUG\tNAME\tSTATUS\tDONE\tOPEN\tTOTAL")
			for _, epic := range epics {
				fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\t%d\n", epic.Slug, epic.Name, epic.Status, epic.Progress.Done, epic.Progress.Open, epic.Progress.Total)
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
			_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\n", epic.Slug, epic.Name)
			return err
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
