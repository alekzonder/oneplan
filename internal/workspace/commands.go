package workspace

import (
	"encoding/json"
	"fmt"
	"github.com/alekzonder/oneplan/internal/planning"
	"github.com/alekzonder/oneplan/internal/provider"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	"maps"
	"strings"
)

func (w *Workspace) remote(op string, args []string, refresh bool) error {
	data, err := w.root.ReadFile("oneplan.yaml")
	if err != nil {
		return err
	}
	p, err := provider.Open(data)
	if err != nil {
		return err
	}
	w.Fields = p.Desc.Fields
	w.Order = p.Desc.Order
	c, err := w.cached(p, p.Desc, refresh)
	if err != nil {
		return err
	}
	if op == "publish" {
		if err = w.Organize(false); err != nil {
			return err
		}
	}
	switch op {
	case "pull":
		return w.Pull(c)
	case "resolve":
		return w.Resolve(c, w.ID(args[0]), args[1], args[2])
	case "publish":
		return w.Publish(c, w.ID(args[0]))
	case "recover":
		return w.bind(c, args[0], args[1], nil)
	}
	return fmt.Errorf("unknown operation %s", op)
}
func (w *Workspace) report(diff bool) []Task { return w.reportFor(diff, nil) }
func (w *Workspace) reportFor(diff bool, b *Batch) []Task {
	out := []Task{}
	for _, k := range keys(w.Docs) {
		if b != nil && !b.Selected[k] && !b.Added[k] {
			continue
		}
		d, e := w.Docs[k], w.Entries[k]
		item := Task{"task": k, "path": d.Path}
		switch {
		case d.Task["key"] == nil:
			item["state"] = "draft"
		case e == nil:
			item["state"] = "missing base"
		default:
			w.fillReport(k, item, diff, b)
			if len(item) == 2 {
				continue
			}
			if diff {
				item["base"] = maps.Clone(e.Base)
				item["local"] = d.Task
				item["remote"] = w.Records[k].Task
			}
		}
		item["id"] = d.Task["id"]
		out = append(out, item)
	}
	for _, k := range keys(w.Pending) {
		if b != nil && !b.Selected[k] {
			continue
		}
		out = append(out, Task{"pending": k, "key": w.Pending[k]})
	}
	for _, k := range keys(w.Entries) {
		if w.Docs[k] == nil && (b == nil || b.Selected[k]) {
			out = append(out, Task{"restore": k})
		}
	}
	return out
}
func (w *Workspace) fillReport(k string, item Task, diff bool, b *Batch) {
	e := w.Entries[k]
	changes := w.changes(k)
	if b != nil {
		changes = b.Jobs[k]
		if reason := b.rejected[k]; reason != "" {
			item["warning"] = reason
		}
	}
	if len(changes) > 0 {
		item["push"] = changes
	}
	if len(e.Conflicts) > 0 && (b == nil || !b.Added[k]) {
		item["conflicts"] = e.Conflicts
	}
	if msg := w.Missing[k]; msg != "" {
		item["missing"] = msg
	}
	if rec, ok := w.Records[k]; ok && !rec.Selected && !rec.Descendant && !diff {
		item["selection"] = "outside queries"
	}
	if e.Warning != "" && !diff {
		item["warning"] = e.Warning
	}
	if b == nil && e.OrderIssue != "" {
		item["order_issue"] = e.OrderIssue
	}
}
func (w *Workspace) execute(cmd *cobra.Command, args []string) error {
	op := cmd.Name()
	switch op {
	case "recover":
		if d := w.Docs[args[0]]; d != nil {
			args[0] = text(d.Task["id"])
		}
		negative, _ := cmd.Flags().GetBool("not-created")
		if negative && len(args) == 1 {
			return w.NotCreated(args[0])
		}
		if negative || len(args) != 2 {
			return fmt.Errorf("provide either a confirmed key or --not-created")
		}
		return w.remote(op, args, false)
	case "status":
		return w.Organize(true)
	case "organize":
		dry, _ := cmd.Flags().GetBool("dry-run")
		return w.Organize(dry)
	case "start", "done", "cancel", "reopen", "expand":
		recursive, _ := cmd.Flags().GetBool("recursive")
		return w.transition(op, args[0], recursive)
	case "add", "remove":
		return w.Dep(op, args[0], args[1])
	case "edit", "create", "update":
		fields := Task{}
		for _, flag := range []string{"title", "parent", "type", "queue", "planning-status", "slug"} {
			if cmd.Flags().Changed(flag) {
				v, _ := cmd.Flags().GetString(flag)
				fields[strings.ReplaceAll(flag, "-", "_")] = v
			}
		}
		if cmd.Flags().Changed("importance") {
			fields["importance"], _ = cmd.Flags().GetInt("importance")
		}
		return w.Edit(op, args[0], fields)
	case "move":
		for _, flag := range []string{"first", "last", "before", "after"} {
			if cmd.Flags().Changed(flag) {
				target, _ := cmd.Flags().GetString(flag)
				return w.Move(args[0], flag, target)
			}
		}
		return fmt.Errorf("missing position")
	default:
		refresh, _ := cmd.Flags().GetBool("refresh-cache")
		return w.remote(op, args, refresh)
	}
}
func run(cmd *cobra.Command, args []string, asJSON bool) error {
	if cmd.Name() == "init" {
		existing, err := initWorkspace()
		if err != nil {
			return err
		}
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(Task{"workspace": ".", "config": "oneplan.yaml", "existing_settings": existing})
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Workspace ready. Configure oneplan.yaml.")
		if existing {
			fmt.Fprintln(cmd.OutOrStdout(), "Existing VS Code settings preserved. Set explorer.sortOrder to mixed to sort folders and files together.")
		}
		return nil
	}
	w, err := Open()
	if err != nil {
		return err
	}
	defer w.Close()
	w.human = !asJSON
	switch cmd.Name() {
	case "diff", "sync", "push":
		return w.runBatch(cmd, args, asJSON)
	}
	if err = w.execute(cmd, args); err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	report := cmd.Name() == "status"
	var items []Task
	if report {
		items = w.report(false)
	}
	if asJSON {
		result := Task{"snapshot": w.Time, "changes": items, "messages": w.Log, "problems": w.Problems}
		if cmd.Name() == "create" {
			result["id"] = w.created
		}
		if err = json.NewEncoder(out).Encode(result); err != nil {
			return err
		}
	} else {
		if report {
			w.printReport(out, items, false, false)
		}
		if w.preview != nil {
			for _, k := range keys(w.preview) {
				fmt.Fprintln(out, w.label(k))
				planning.Change{From: w.Docs[k].Path, To: w.preview[k]}.Print(out)
			}
		} else {
			for _, line := range w.Log {
				fmt.Fprintln(out, line)
			}
		}
		for _, line := range w.Problems {
			fmt.Fprintln(cmd.ErrOrStderr(), line)
		}
	}
	if len(w.Problems) > 0 {
		return fmt.Errorf("%d synchronization problems", len(w.Problems))
	}
	return nil
}
func Commands(asJSON *bool) []*cobra.Command {
	commands := planning.Commands(func(name string) (planning.View, error) {
		w, err := Open()
		if err != nil {
			return planning.View{}, err
		}
		defer w.Close()
		v := w.View()
		var cfg struct{ Planning planning.Config }
		data, err := w.root.ReadFile("oneplan.yaml")
		if err != nil {
			return v, err
		}
		if err = yaml.Unmarshal(data, &cfg); err != nil {
			return v, fmt.Errorf("invalid planning configuration in oneplan.yaml")
		}
		v.Config = cfg.Planning
		if name == "check" {
			if err := w.Organize(true); err != nil {
				return v, err
			}
			v.OrderDiagnostics = w.orderDiagnostics()
			v.Layout = map[string]planning.Change{}
			for k, to := range w.preview {
				v.Layout[k] = planning.Change{From: w.Docs[k].Path, To: to}
			}
			for k, msg := range w.issues {
				v.Warnings[k] = strings.TrimSpace(v.Warnings[k] + " " + msg)
			}
		}
		return v, nil
	}, asJSON)
	command := func(use, short string) *cobra.Command {
		return &cobra.Command{Use: use, Short: short, Args: cobra.ExactArgs(strings.Count(use, " ")), RunE: func(cmd *cobra.Command, args []string) error { return run(cmd, args, *asJSON) }}
	}
	for _, c := range commands {
		if c.Name() == "dep" {
			c.AddCommand(command("add <task> <blocker>", "Add a local dependency"), command("remove <task> <blocker>", "Remove a local dependency"))
		}
	}
	for _, use := range []string{"create <title>", "update <task>"} {
		c := command(use, "Write local task fields")
		if c.Name() == "update" {
			c.Flags().String("title", "", "task title")
		}
		for _, f := range []string{"type", "queue", "parent", "planning-status", "slug"} {
			c.Flags().String(f, "", f)
		}
		c.Flags().Int("importance", 0, "sibling position starting at 1")
		commands = append(commands, c)
	}
	move := command("move <task>", "Reorder active siblings by position")
	move.Flags().Bool("first", false, "first sibling")
	move.Flags().Bool("last", false, "last sibling")
	move.Flags().String("before", "", "before sibling")
	move.Flags().String("after", "", "after sibling")
	move.MarkFlagsMutuallyExclusive("first", "last", "before", "after")
	recoverCmd := command("recover <id> [key]", "Reconcile a pending creation after checking the remote queue")
	recoverCmd.Args = cobra.RangeArgs(1, 2)
	recoverCmd.Flags().Bool("not-created", false, "confirm creation definitely failed and allow another publication")
	organize := command("organize", "Apply YAML hierarchy, file names and positions")
	organize.Flags().Bool("dry-run", false, "Preview changes without writing files")
	for _, name := range []string{"done", "cancel"} {
		c := command(name+" <task>", "Set local task status to "+name)
		c.Flags().Bool("recursive", false, "Include active descendants")
		commands = append(commands, c)
	}
	for _, op := range []string{"diff", "push", "sync"} {
		c := command(op+" [tasks...]", map[string]string{"diff": "Preview changes to published tasks", "sync": "Pull, preview, then ask before pushing", "push": "Send the selected changes"}[op])
		c.Args = cobra.ArbitraryArgs
		c.Flags().String("tree", "", "Root task ID or key, including local and remote descendants")
		c.Flags().Bool("skip-unavailable", false, "Skip inaccessible branches with --tree")
		if op == "sync" {
			c.Flags().BoolP("yes", "y", false, "Push without a confirmation prompt")
		}
		commands = append(commands, c)
	}
	task := &cobra.Command{Use: "task", Short: "Manage task membership"}
	task.AddCommand(projectCommand(asJSON))
	pull := command("pull", "Refresh and merge remote tasks")
	pull.Flags().Bool("refresh-cache", false, "Rebuild the module cache")
	return append(commands, move, recoverCmd, organize, task,
		command("start <task>", "Start work on a local task"), command("reopen <task>", "Return a local task to the active tree"),
		command("init", "Initialize a local workspace"), command("status", "Show workspace changes and pending creations"),
		command("edit <task>", "Open the Markdown file in EDITOR"), pull,

		command("publish <task>", "Create a remote task from one draft"),
		command("resolve <task> <field> <local|remote>", "Resolve a field conflict"),
		command("expand <task>", "Give a task its own folder for notes"))
}
