package planning

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/alekzonder/oneplan/pkg/module"
	"github.com/spf13/cobra"
)

type report struct {
	Snapshot string         `json:"snapshot"`
	Tasks    []row          `json:"tasks"`
	Cycles   [][]string     `json:"cycles,omitempty"`
	Counts   map[string]int `json:"counts,omitempty"`
}

func Commands(load func() (View, error), jsonOutput *bool) []*cobra.Command {
	var tracker bool
	command := func(use, short string) *cobra.Command {
		c := &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs}
		if strings.Contains(use, "<") {
			c.Args = cobra.ExactArgs(1)
		}
		if strings.Contains(use, "[") {
			c.Args = cobra.MaximumNArgs(1)
		}
		c.RunE = func(cmd *cobra.Command, args []string) error {
			v, err := load()
			if err != nil {
				return err
			}
			name := cmd.Name()
			if cmd.Parent().Name() == "dep" {
				name = "dep " + name
			}
			result, err := v.query(name, strings.Join(args, ""), tracker && name == "tree")
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if *jsonOutput {
				err = json.NewEncoder(out).Encode(result)
			} else {
				result.print(out)
			}
			if err == nil && name == "check" && (len(result.Cycles) > 0 || len(result.Tasks) > 0) {
				return fmt.Errorf("plan needs review")
			}
			return err
		}
		return c
	}
	tree := command("tree [key]", "Show the task hierarchy")
	tree.Flags().BoolVar(&tracker, "tracker", false, "Use the saved snapshot only")
	dep := &cobra.Command{Use: "dep", Short: "Inspect or edit dependencies"}
	dep.AddCommand(command("list [key]", "List effective blockers"), command("tree <key>", "Trace blockers"), command("cycles", "Show dependency and hierarchy cycles"))
	return []*cobra.Command{
		command("overview", "Count tasks by planning status"),
		command("list", "List local tasks and drafts"),
		command("show <key>", "Read a document"),
		tree, dep,
		command("graph", "Show effective dependencies"),
		command("check", "Find broken links, cycles and uncertain data"),
		command("ready", "Rank tasks available to start"),
		command("blocked", "Explain exclusions from the queue"),
		command("explain <key>", "Explain readiness and priority"),
	}
}

func (v View) merged(tracker bool) (map[string]module.Task, map[string]bool) {
	tasks := v.snapshot()
	parents := map[string]bool{}
	for _, task := range tasks {
		parents[parent(task)] = true
	}
	if !tracker {
		for k, l := range v.Local {
			parents[parent(l)] = true
			if _, ok := l["depends_on"]; !ok && len(deps(tasks[k])) > 0 {
				l = maps.Clone(l)
				l["depends_on"] = deps(tasks[k])
			}
			tasks[k] = l
		}
	}
	return tasks, parents
}

func (v View) query(name, key string, tracker bool) (report, error) {
	out := report{Snapshot: v.Time, Tasks: []row{}}
	tasks, parents := v.merged(tracker)
	if key != "" && (tasks[key] == nil || name == "show" && v.Local[key] == nil) {
		return out, fmt.Errorf("unknown task %q", key)
	}
	switch name {
	case "graph", "check", "dep cycles":
		out.Cycles = Cycles(tasks)
		if name == "dep cycles" {
			return out, nil
		}
	case "overview":
		out.Counts = map[string]int{"total": len(v.Local)}
		for _, l := range v.Local {
			out.Counts[module.Text(l["planning_status"])]++
		}
		return out, nil
	case "tree", "dep tree":
		out.Tasks = v.tree(tasks, key, name == "dep tree", tracker)
		return out, nil
	}
	for _, k := range slices.Sorted(maps.Keys(tasks)) {
		if key != "" && k != key {
			continue
		}
		if v.Local[k] == nil && slices.Contains([]string{"ready", "blocked", "list"}, name) {
			continue
		}
		item := v.assess(k, parents)
		switch name {
		case "show":
			item.Task = v.Local[k]
		case "check":
			if !v.needsReview(item) {
				continue
			}
		case "ready":
			if !item.Ready {
				continue
			}
		case "blocked":
			if item.Ready {
				continue
			}
		}
		out.Tasks = append(out.Tasks, item)
	}
	if name == "ready" {
		slices.SortFunc(out.Tasks, compare)
	}
	return out, nil
}

func (v View) needsReview(item row) bool {
	if v.Conflicts[item.Key] != "" || len(item.Warnings) > 0 || !validLinks(v.Local[item.Key]) || !validLinks(v.Remote[item.Key].Task) {
		return true
	}
	if item.Parent != "" && v.Local[item.Parent] == nil && v.Remote[item.Parent].Task == nil {
		return true
	}
	for _, k := range item.Depends {
		if v.Remote[k].Task == nil && v.Local[k] == nil || v.Remote[k].State == "unknown" {
			return true
		}
	}
	return item.State == "unknown"
}

func (v View) tree(tasks map[string]module.Task, key string, dependencies, tracker bool) []row {
	children := map[string][]string{}
	keys := slices.Sorted(maps.Keys(tasks))
	for _, k := range keys {
		p := parent(tasks[k])
		if tasks[p] == nil {
			p = ""
		}
		children[p] = append(children[p], k)
	}
	seen := map[string]bool{}
	rows := []row{}
	var visit func(string, int)
	visit = func(k string, depth int) {
		if seen[k] {
			return
		}
		seen[k] = true
		task := tasks[k]
		r := v.Remote[k]
		item := row{Key: k, Depth: depth, Parent: parent(task), Title: module.Text(task["title"]), State: r.State, Context: !r.Selected && (tracker || v.Local[k] == nil)}
		if !tracker {
			item.Planning = module.Text(task["planning_status"])
		}
		next := children[k]
		if dependencies {
			v.blockers(&item)
			next = item.Depends
		}
		rows = append(rows, item)
		for _, child := range next {
			visit(child, depth+1)
		}
	}
	if key != "" {
		visit(key, 0)
	} else {
		for _, root := range children[""] {
			visit(root, 0)
		}
		for _, k := range keys {
			visit(k, 0)
		}
	}
	return rows
}

func (out report) print(w io.Writer) {
	fmt.Fprintln(w, "snapshot", out.Snapshot)
	for _, k := range slices.Sorted(maps.Keys(out.Counts)) {
		fmt.Fprintln(w, k, out.Counts[k])
	}
	for _, item := range out.Tasks {
		fmt.Fprint(w, strings.Repeat("  ", item.Depth), item.Key, " ", item.Title)
		if item.Context {
			fmt.Fprint(w, " [context]")
		}
		if item.State != "" {
			fmt.Fprint(w, " ", item.State)
		}
		if item.Planning != "" {
			fmt.Fprint(w, " planning=", item.Planning)
		}
		if item.Ready {
			fmt.Fprint(w, " [ready]")
		}
		if len(item.Path) > 0 {
			fmt.Fprint(w, " ", item.Path)
		}
		if len(item.Projects) > 0 {
			fmt.Fprint(w, " ", item.Projects)
		}
		if len(item.Depends) > 0 {
			fmt.Fprint(w, " -> ", strings.Join(item.Depends, ", "))
		}
		for _, msg := range item.Reasons {
			fmt.Fprint(w, " | ", msg)
		}
		for _, msg := range item.Warnings {
			fmt.Fprint(w, " | warning: ", msg)
		}
		fmt.Fprintln(w)
		for _, field := range slices.Sorted(maps.Keys(item.Task)) {
			fmt.Fprintln(w, field, item.Task[field])
		}
	}
	for _, cycle := range out.Cycles {
		fmt.Fprintln(w, "cycle", strings.Join(cycle, " -> "))
	}
}
