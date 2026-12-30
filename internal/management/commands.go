// Package management supplies release commands independent of a workspace.
package management

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/alekzonder/oneplan/internal/github"
	"github.com/alekzonder/oneplan/internal/install"
	"github.com/alekzonder/oneplan/internal/provider"
	"github.com/alekzonder/oneplan/internal/version"
	"github.com/spf13/cobra"
)

func client() github.Client {
	return github.New(os.Getenv("ONEPLAN_GITHUB_API"), os.Getenv("GITHUB_TOKEN"))
}

func Commands() []*cobra.Command {
	m := &install.Manager{OS: runtime.GOOS, Arch: runtime.GOARCH}
	modules := &cobra.Command{
		Use: "module", Short: "Manage trusted task modules from GitHub Releases",
		PersistentPreRunE: func(_ *cobra.Command, _ []string) error {
			m.Client = client()
			var err error
			if m.Dir == "" {
				m.Dir, err = provider.Dir()
			}
			return err
		},
	}
	modules.PersistentFlags().StringVar(&m.Dir, "modules-dir", "", "module directory (default ONEPLAN_MODULES_DIR or modules beside oneplan)")
	modules.AddCommand(&cobra.Command{
		Use:     "install <owner/repo> [name[@version]...]",
		Short:   "Verify and run named modules, or all modules of the latest stable release",
		Example: "  oneplan module install alekzonder/oneplan yandex-tracker",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			found, err := m.Install(cmd.Context(), args[0], args[1:])
			for _, f := range found {
				fmt.Fprintf(cmd.OutOrStdout(), "installed %s %s from %s into %s\n", f.Name, f.Tag, f.Repo, m.Dir)
			}
			return err
		},
	}, &cobra.Command{
		Use: "update [name...]", Short: "Update named modules or all managed modules",
		RunE: func(cmd *cobra.Command, args []string) error {
			found, skipped, err := m.Update(cmd.Context(), args)
			for _, f := range found {
				fmt.Fprintf(cmd.OutOrStdout(), "updated %s to %s\n", f.Name, f.Tag)
			}
			for _, reason := range skipped {
				fmt.Fprintln(cmd.OutOrStdout(), "skipped", reason)
			}
			if err == nil && len(found)+len(skipped) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "no managed modules")
			}
			return err
		},
	})
	var want string
	self := &cobra.Command{
		Use: "self-update", Short: "Update oneplan and managed bundled modules together", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			exe, err := os.Executable()
			if err != nil {
				return err
			}
			exe, err = filepath.EvalSymlinks(exe)
			if err != nil {
				return err
			}
			m.Dir, err = provider.Dir()
			if err != nil {
				return err
			}
			m.Client = client()
			next, err := m.SelfUpdate(cmd.Context(), install.CoreRepo, want, exe)
			if err != nil {
				return err
			}
			switch next {
			case "":
				fmt.Fprintln(cmd.OutOrStdout(), "already running oneplan", version.Version)
			case version.Version:
				fmt.Fprintln(cmd.OutOrStdout(), "updated bundled modules for oneplan", next)
			default:
				fmt.Fprintf(cmd.OutOrStdout(), "updated oneplan %s -> %s\n", version.Version, next)
			}
			return nil
		},
	}
	self.Flags().StringVar(&want, "version", "", "specific version to install (default latest stable)")
	return []*cobra.Command{modules, self}
}
