package workspace

import (
	"encoding/json"
	"fmt"
	"github.com/alekzonder/oneplan/internal/planning"
	"github.com/alekzonder/oneplan/internal/provider"
	"github.com/spf13/cobra"
	"strings"
)

func (w *Workspace) remote(op string, args []string) error {
	data, err := w.root.ReadFile("config.yaml")
	if err != nil {
		return err
	}
	c, err := provider.Open(data)
	if err != nil {
		return err
	}
	w.Fields = c.Desc.Fields
	switch op {
	case "pull":
		return w.Pull(c)
	case "sync":
		if err = w.Pull(c); err != nil {
			return err
		}
		return w.Push(c, "")
	case "push":
		return w.Push(c, "")
	case "resolve":
		return w.Resolve(c, w.ID(args[0]), args[1], args[2])
	case "publish":
		return w.Publish(c, w.ID(args[0]))
	case "recover":
		return w.bind(c, strings.TrimPrefix(args[0], ".oneplan/"), args[1], nil)
	}
	return fmt.Errorf("unknown operation %s", op)
}
func (w *Workspace) report(diff bool) []Task {
	out := []Task{}
	for _, k := range keys(w.Docs) {
		d, e := w.Docs[k], w.Entries[k]
		item := Task{"task": k, "path": d.Path}
		switch {
		case d.Task["key"] == nil:
			item["state"] = "draft"
		case e == nil:
			item["state"] = "missing base"
		default:
			changes := w.changes(k)
			if len(changes) > 0 {
				item["push"] = changes
			}
			if len(e.Conflicts) > 0 {
				item["conflicts"] = e.Conflicts
			}
			if msg := w.Missing[k]; msg != "" {
				item["missing"] = msg
			}
			if rec, ok := w.Records[k]; ok && !rec.Selected && !diff {
				item["selection"] = "outside queries"
			}
			if e.Warning != "" && !diff {
				item["warning"] = e.Warning
			}
			if len(item) == 2 {
				continue
			}
			if diff {
				item["base"] = e.Base
				item["local"] = d.Task
				item["remote"] = w.Records[k].Task
			}
		}
		item["id"] = d.Task["oneplan_id"]
		out = append(out, item)
	}
	for _, k := range keys(w.Pending) {
		out = append(out, Task{"pending": k, "key": w.Pending[k]})
	}
	for _, k := range keys(w.Entries) {
		if w.Docs[k] == nil {
			out = append(out, Task{"restore": k})
		}
	}
	return out
}
func (w *Workspace) execute(cmd *cobra.Command, args []string) error {
	op := cmd.Name()
	switch op {
	case "recover":
		if d := w.ids[args[0]]; d != nil {
			args[0] = d.Path
		}
		negative, _ := cmd.Flags().GetBool("not-created")
		if negative && len(args) == 1 {
			return w.NotCreated(strings.TrimPrefix(args[0], ".oneplan/"))
		}
		if negative || len(args) != 2 {
			return fmt.Errorf("provide either a confirmed key or --not-created")
		}
		return w.remote(op, args)
	case "status", "diff":
		return nil
	case "archive":
		return w.Archive(args[0])
	case "add", "remove":
		return w.Dep(op, args[0], args[1])
	case "edit", "create", "update":
		fields := Task{}
		for _, flag := range []string{"title", "parent", "type", "queue", "planning-status"} {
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
		return w.remote(op, args)
	}
}
func run(cmd *cobra.Command, args []string, asJSON bool) error {
	if cmd.Name() == "init" {
		if err := Init(); err != nil {
			return err
		}
		if asJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(Task{"workspace": ".oneplan"})
		}
		fmt.Fprintln(cmd.OutOrStdout(), "Workspace ready. Configure .oneplan/config.yaml.")
		return nil
	}
	w, err := Open()
	if err != nil {
		return err
	}
	defer w.Close()
	if err = w.execute(cmd, args); err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	report := cmd.Name() == "status" || cmd.Name() == "diff"
	var items []Task
	if report {
		items = w.report(cmd.Name() == "diff")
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
		if cmd.Name() == "status" && w.Time == "" {
			fmt.Fprintln(out, "Not synchronized yet.")
		} else if report && w.Time != "" {
			fmt.Fprintln(out, "Snapshot:", w.Time)
		}
		for _, item := range items {
			b, err := json.MarshalIndent(item, "", "  ")
			if err != nil {
				return err
			}
			fmt.Fprintln(out, string(b))
		}
		for _, line := range w.Log {
			fmt.Fprintln(out, line)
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
	commands := planning.Commands(func() (planning.View, error) {
		w, err := Open()
		if err != nil {
			return planning.View{}, err
		}
		defer w.Close()
		return w.View(), nil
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
		for _, f := range []string{"type", "queue", "parent", "planning-status"} {
			c.Flags().String(f, "", f)
		}
		c.Flags().Int("importance", 0, "rank from 0 to 110")
		commands = append(commands, c)
	}
	move := command("move <task>", "Reorder ordinary siblings by importance")
	move.Flags().Bool("first", false, "first sibling")
	move.Flags().Bool("last", false, "last sibling")
	move.Flags().String("before", "", "before sibling")
	move.Flags().String("after", "", "after sibling")
	move.MarkFlagsMutuallyExclusive("first", "last", "before", "after")
	recoverCmd := command("recover <path> [key]", "Reconcile a pending creation after checking the remote queue")
	recoverCmd.Args = cobra.RangeArgs(1, 2)
	recoverCmd.Flags().Bool("not-created", false, "confirm creation definitely failed and allow another publication")
	return append(commands, move, recoverCmd,
		command("init", "Initialize a local workspace"), command("status", "Show workspace changes and pending creations"), command("diff", "Show local changes against base and snapshot"),
		command("edit <task>", "Open the Markdown file in EDITOR"), command("pull", "Refresh and merge remote tasks"),
		command("push", "Send changes to published tasks"), command("sync", "Pull and push independent changes"),
		command("publish <task>", "Create a remote task from one draft"),
		command("resolve <task> <field> <local|remote>", "Resolve a field conflict"),
		command("archive <project>", "Move a local project to the archive"))
}
