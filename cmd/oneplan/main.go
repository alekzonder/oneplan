package main

import (
	"fmt"
	"io"
	"os"

	"github.com/alekzonder/oneplan/internal/management"
	"github.com/alekzonder/oneplan/internal/version"
	"github.com/alekzonder/oneplan/internal/workspace"
	"github.com/alekzonder/oneplan/skills"
	"github.com/spf13/cobra"
)

func root() *cobra.Command {
	c := &cobra.Command{Use: "oneplan", Short: "Plan in Markdown and synchronize tasks", Version: version.Version, SilenceUsage: true, SilenceErrors: true}
	var asJSON bool
	c.PersistentFlags().BoolVar(&asJSON, "json", false, "print structured workspace results")
	c.AddCommand(&cobra.Command{
		Use:   "guide",
		Short: "Read the offline guide to planning and synchronization",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := io.WriteString(cmd.OutOrStdout(), skills.Guide())
			return err
		},
	})
	c.AddCommand(workspace.Commands(&asJSON)...)
	c.AddCommand(management.Commands()...)
	return c
}
func main() {
	if err := root().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
