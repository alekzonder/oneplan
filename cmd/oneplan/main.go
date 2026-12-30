package main

import (
	"fmt"
	"github.com/alekzonder/oneplan/internal/management"
	"github.com/alekzonder/oneplan/internal/version"
	"github.com/alekzonder/oneplan/internal/workspace"
	"github.com/spf13/cobra"
	"os"
)

func root() *cobra.Command {
	c := &cobra.Command{Use: "oneplan", Short: "Plan in Markdown and synchronize tasks", Version: version.Version, SilenceUsage: true, SilenceErrors: true}
	var asJSON bool
	c.PersistentFlags().BoolVar(&asJSON, "json", false, "print structured workspace results")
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
