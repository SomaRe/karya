package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func init() {
	rootCmd.AddCommand(useCmd)
}

var useCmd = &cobra.Command{
	Use:   "use <project>",
	Short: "Associate the current directory with a project",
	Long:  "Associate the canonical current directory with a project in Karya's database. No file is created in the selected directory.",
	Args:  cobra.ExactArgs(1),
	RunE:  runUse,
}

func runUse(cmd *cobra.Command, args []string) error {
	svc, err := serviceFor(cmd)
	if err != nil {
		return err
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("get working directory: %w", err)
	}
	projectContext, err := svc.UseProject(commandContext(), args[0], cwd)
	if err != nil {
		return err
	}
	return writeResource(cmd, projectContext, func() error {
		_, err := fmt.Fprintf(cmd.OutOrStdout(), "Using project %s for %s\n", projectContext.ProjectKey, projectContext.Path)
		return err
	})
}
