package workspace

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/alekzonder/oneplan/internal/planning"
	"github.com/alekzonder/oneplan/pkg/module"
	"github.com/spf13/cobra"
)

func editRoles(value any, op string, id int, asSecondary bool) (map[string]any, error) {
	primary, secondary, err := module.ParseProjects(value)
	if err != nil {
		return nil, err
	}
	switch op {
	case "add":
		secondary = append(secondary, id)
	case "set":
		primary = id
	case "demote":
		if primary == id {
			primary = 0
			secondary = append(secondary, id)
		} else if !slices.Contains(secondary, id) {
			return nil, fmt.Errorf("project %d is not primary", id)
		}
	case "remove":
		if asSecondary {
			secondary = slices.DeleteFunc(secondary, func(n int) bool { return n == id })
		} else if primary == id {
			primary = 0
		}
	default:
		return nil, fmt.Errorf("invalid project operation")
	}
	return module.ProjectRoles(primary, secondary), nil
}

func (w *Workspace) projectChanges(s Scope, op string, id int, asSecondary bool) ([]Task, error) {
	var parents map[string]bool
	if op == "demote" {
		parents = w.projectParents()
	}
	var rows = []Task{}
	updates := map[string]any{}
	for _, k := range keys(s.Selected) {
		if s.tree != "" && projectRecord(k) {
			continue
		}
		d := w.Docs[k]
		if text(d.Task["key"]) == "" {
			s.Skipped[k] = "unpublished draft"
			continue
		}
		if parents[k] {
			return nil, fmt.Errorf("%s: cannot demote primary project on a task with children", k)
		}
		current := w.Records[k].Task["projects"]
		local := d.Task["projects"]
		if op != "list" {
			if w.Fields["projects"] != "bidirectional" || current == nil || w.Entries[k] == nil || w.Missing[k] != "" {
				return nil, fmt.Errorf("%s: project membership unavailable or read-only; run pull", k)
			}
			if _, ok := w.Entries[k].Conflicts["projects"]; ok {
				return nil, fmt.Errorf("%s: resolve projects conflict first", k)
			}
			next, err := editRoles(local, op, id, asSecondary)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", k, err)
			}
			if !equal(next, local) {
				updates[k] = next
			}
			local = next
		}
		rows = append(rows, Task{"id": d.Task["id"], "key": k, "remote": current, "local": local})
	}
	if len(updates) > 0 {
		for k, v := range updates {
			w.Docs[k].Task["projects"] = v
		}
		if err := w.Organize(false); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func (w *Workspace) projectParents() map[string]bool {
	parents := map[string]bool{}
	for _, d := range w.Docs {
		parents[w.ID(text(d.Task["parent"]))] = true
	}
	for k, r := range w.Records {
		parents[text(r.Task["parent"])] = true
		if len(r.Children) > 0 {
			parents[k] = true
		}
	}
	return parents
}

func roleText(value any) string {
	if value == nil {
		return "unknown"
	}
	p, s := module.Projects(value)
	primary := "none"
	if p > 0 {
		primary = fmt.Sprint(p)
	}
	return fmt.Sprintf("primary %s, secondary %v", primary, s)
}
func projectCommand(asJSON *bool) *cobra.Command {
	project := &cobra.Command{Use: "project", Short: "Inspect or locally edit project membership"}
	short := map[string]string{
		"list":   "Compare snapshot and local roles",
		"add":    "Add a secondary project with --secondary",
		"remove": "Remove the matching primary or secondary project",
		"set":    "Replace the primary project",
		"demote": "Move the primary project to secondary membership",
	}
	for _, op := range keys(short) {
		use := op + " <task>"
		n := 1
		if op != "list" {
			use += " <project>"
			n++
		}
		c := &cobra.Command{Use: use, Short: short[op], Args: cobra.ExactArgs(n)}
		c.Flags().Bool("tree", false, "Include the task and descendants")
		c.Flags().Bool("skip-unavailable", false, "Skip inaccessible branches with --tree")
		if op == "set" || op == "remove" {
			c.Flags().Bool("primary", false, "Edit the primary project (default)")
		}
		if op == "add" || op == "remove" {
			c.Flags().Bool("secondary", false, "Edit secondary membership")
		}
		if op == "remove" {
			c.MarkFlagsMutuallyExclusive("primary", "secondary")
		}
		c.RunE = func(cmd *cobra.Command, args []string) error { return runProject(cmd, args, *asJSON) }
		project.AddCommand(c)
	}
	return project
}
func runProject(cmd *cobra.Command, args []string, asJSON bool) error {
	if args[0] == "" {
		return fmt.Errorf("task ID or key is required")
	}
	tree, _ := cmd.Flags().GetBool("tree")
	skip, _ := cmd.Flags().GetBool("skip-unavailable")
	if skip && !tree {
		return fmt.Errorf("--skip-unavailable requires --tree")
	}
	asSecondary, _ := cmd.Flags().GetBool("secondary")
	if cmd.Flags().Changed("secondary") && !asSecondary {
		return fmt.Errorf("omit --secondary to use the default role")
	}
	if cmd.Name() == "add" && !asSecondary {
		return fmt.Errorf("add requires --secondary")
	}
	var id int
	var err error
	if len(args) > 1 {
		id, err = planning.ParseProject(args[1])
		if err != nil {
			return err
		}
	}
	w, err := Open()
	if err != nil {
		return err
	}
	defer w.Close()
	var s Scope
	if tree {
		s, err = w.Scope(nil, args[0], skip)
	} else {
		s, err = w.Scope(args[:1], "", false)
	}
	if err != nil {
		return err
	}
	rows, err := w.projectChanges(s, cmd.Name(), id, asSecondary)
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if asJSON {
		return json.NewEncoder(out).Encode(Task{"tasks": rows, "skipped": s.Skipped})
	}
	for _, item := range rows {
		fmt.Fprintln(out, w.label(text(item["key"])))
		fmt.Fprintln(out, "  Tracker:", roleText(item["remote"]))
		fmt.Fprintln(out, "  Local:  ", roleText(item["local"]))
	}
	for _, k := range keys(s.Skipped) {
		fmt.Fprintln(out, "Skipped", k, s.Skipped[k])
	}
	return nil
}
