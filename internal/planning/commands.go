package planning

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/alekzonder/oneplan/pkg/module"
	"github.com/spf13/cobra"
)

type report struct {
	Snapshot string         `json:"snapshot"`
	Tasks    []row          `json:"tasks"`
	Cycles   [][]string     `json:"cycles,omitempty"`
	Counts   map[string]int `json:"counts,omitempty"`
}

type options struct {
	tracker, reverse, all, completed bool
	depth, limit                     int
}

func Commands(load func(name string) (View, error), jsonOutput *bool) []*cobra.Command {
	var opts options
	command := func(use, short string) *cobra.Command {
		c := &cobra.Command{Use: use, Short: short, Args: cobra.NoArgs}
		if strings.Contains(use, "<") {
			c.Args = cobra.ExactArgs(1)
		}
		if strings.Contains(use, "[") {
			c.Args = cobra.MaximumNArgs(1)
		}
		c.RunE = func(cmd *cobra.Command, args []string) error {
			v, err := load(cmd.Name())
			if err != nil {
				return err
			}
			name := cmd.Name()
			if cmd.Parent().Name() == "dep" {
				name = "dep " + name
			}
			if opts.limit < 0 || (opts.depth < 0 && cmd.Flags().Changed("depth")) {
				return fmt.Errorf("limit and depth must be nonnegative")
			}
			key := strings.Join(args, "")
			if resolved := v.Aliases[key]; resolved != "" {
				key = resolved
			}
			result, err := v.query(name, key, opts)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if *jsonOutput {
				err = json.NewEncoder(out).Encode(result)
			} else {
				switch name {
				case "list":
					return result.list(out, v.Local)
				case "graph":
					result.printGraph(out)
				case "check":
					return v.printCheck(out, result)
				default:
					result.print(out)
				}
			}
			if err == nil && name == "check" && (len(result.Cycles) > 0 || len(result.Tasks) > 0) {
				return fmt.Errorf("plan needs review")
			}
			return err
		}
		return c
	}
	list := command("list", "List active tasks and drafts")
	list.Flags().BoolVar(&opts.completed, "completed", false, "Show completed and cancelled tasks only")
	list.Flags().BoolVar(&opts.all, "all", false, "Include completed and cancelled tasks")
	list.MarkFlagsMutuallyExclusive("completed", "all")
	tree := command("tree [task]", "Show the task hierarchy")
	tree.Flags().BoolVar(&opts.tracker, "tracker", false, "Use the saved snapshot only")
	tree.Flags().IntVar(&opts.depth, "depth", -1, "Maximum hierarchy depth, counting the root as zero")
	ready := command("ready", "Rank tasks available to start")
	ready.Flags().IntVar(&opts.limit, "limit", 0, "Maximum tasks to return, zero for all")
	chain := command("tree <task>", "Trace blockers")
	chain.Flags().BoolVar(&opts.reverse, "reverse", false, "Follow tasks waiting on this blocker")
	dep := &cobra.Command{Use: "dep", Short: "Inspect or edit dependencies"}
	dep.AddCommand(command("list [task]", "List effective blockers"), chain, command("cycles", "Show dependency and hierarchy cycles"))
	return []*cobra.Command{
		command("overview", "Count tasks by planning status"),
		list,
		command("show <task>", "Read a document"),
		tree, dep,
		command("graph [task]", "Order parallel branches and their blockers"),
		command("check", "Find broken links, cycles and uncertain data"),
		ready,
		command("blocked", "Explain exclusions from the queue"),
		command("explain <task>", "Explain readiness and priority"),
	}
}

func (v View) merged(tracker bool) map[string]module.Task {
	tasks := v.snapshot()
	if !tracker {
		for k, l := range v.Local {
			if _, ok := l["depends_on"]; !ok && len(deps(tasks[k])) > 0 {
				l = maps.Clone(l)
				l["depends_on"] = deps(tasks[k])
			}
			tasks[k] = l
		}
	}
	return tasks
}

func (v View) query(name, key string, opts options) (report, error) {
	out := report{Snapshot: v.Time, Tasks: []row{}}
	tasks := v.merged(opts.tracker)
	parents := v.children()
	if slices.Contains([]string{"ready", "blocked", "list", "show"}, name) {
		tasks = v.Local
	}
	if key != "" && tasks[key] == nil {
		return out, fmt.Errorf("unknown task %q", key)
	}
	switch name {
	case "graph":
		return v.graph(tasks, parents, key), nil
	case "check", "dep cycles":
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
		out.Tasks = v.tree(tasks, key, name == "dep tree", opts)
		return out, nil
	}
	for _, k := range slices.Sorted(maps.Keys(tasks)) {
		if key != "" && k != key {
			continue
		}
		item := v.assess(k, parents)
		switch name {
		case "list":
			if !opts.all && v.archived(item) != opts.completed {
				continue
			}
		case "show":
			item.Task = tasks[k]
		case "check":
			if !v.needsReview(&item) {
				continue
			}
		case "ready", "blocked":
			if item.Ready != (name == "ready") {
				continue
			}
		}
		out.Tasks = append(out.Tasks, item)
	}
	if name == "ready" || name == "list" {
		slices.SortFunc(out.Tasks, compare)
		if opts.limit > 0 {
			out.Tasks = out.Tasks[:min(opts.limit, len(out.Tasks))]
		}
	}
	return out, nil
}

func (v View) archived(item row) bool {
	// A clone has completion timestamps before it has a verified snapshot.
	if item.State == "unknown" && !v.draft(item.Key) {
		return v.Local[item.Key]["completed_at"] != nil
	}
	return completed(item.State)
}

func (v View) needsReview(item *row) bool {
	issues := slices.Clone(item.Warnings)
	if conflict := v.Conflicts[item.Key]; conflict != "" {
		issues = append(issues, "Sync conflict: "+conflict)
	}
	if !validLinks(v.Local[item.Key]) || !validLinks(v.Remote[item.Key].Task) {
		issues = append(issues, "Expected a list in depends_on")
	}
	if item.Parent != "" && v.Local[item.Parent] == nil && v.Remote[item.Parent].Task == nil {
		issues = append(issues, "Missing parent: "+item.Parent)
	}
	for _, k := range item.Depends {
		if v.Remote[k].Task == nil && v.Local[k] == nil {
			issues = append(issues, "Missing dependency: "+k)
		} else if v.Remote[k].State == "unknown" {
			issues = append(issues, "Unknown dependency status: "+k)
		}
	}
	if item.State == "unknown" {
		issues = append(issues, "Unknown task status")
	}
	item.issues = issues
	if change, ok := v.Layout[item.Key]; ok {
		item.Warnings = append(item.Warnings, "run oneplan organize: "+change.To)
		return true
	}
	return len(issues) > 0
}

func (v View) tree(tasks map[string]module.Task, key string, dependencies bool, opts options) []row {
	children := map[string][]string{}
	keys := slices.Sorted(maps.Keys(tasks))
	for _, k := range keys {
		if opts.reverse {
			item := row{Key: k}
			v.blockers(&item)
			for _, dep := range item.Depends {
				children[dep] = append(children[dep], k)
			}
			continue
		}
		p := parent(tasks[k])
		if projects := module.Strings(tasks[k]["projects"]); p == "" && len(projects) == 1 {
			p = projects[0]
		}
		if tasks[p] == nil {
			p = ""
		}
		children[p] = append(children[p], k)
	}
	if !opts.tracker {
		ranks := map[string]row{}
		for _, k := range keys {
			r := row{Key: k, ID: module.Text(tasks[k]["id"])}
			v.rank(&r)
			ranks[k] = r
		}
		for _, siblings := range children {
			slices.SortFunc(siblings, func(a, b string) int { return compare(ranks[a], ranks[b]) })
		}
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
		item := row{ID: module.Text(v.Local[k]["id"]), Key: k, Depth: depth, Parent: parent(task), Title: module.Text(task["title"]), State: r.State, Context: !r.Selected && (opts.tracker || v.Local[k] == nil)}
		if !opts.tracker {
			item.Planning = module.Text(task["planning_status"])
			item.State = v.execution(k)
		}
		next := children[k]
		if dependencies && !opts.reverse {
			v.blockers(&item)
			next = item.Depends
		}
		if opts.depth < 0 || depth <= opts.depth {
			rows = append(rows, item)
		}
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

func (out report) list(w io.Writer, tasks map[string]module.Task) error {
	if len(out.Tasks) == 0 {
		_, err := fmt.Fprintln(w, "No tasks.")
		return err
	}
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "ID\tKEY\tSTATUS\tPLANNING\tIMPORTANCE\tTITLE")
	for _, item := range out.Tasks {
		t := tasks[item.Key]
		key, rank := module.Text(t["key"]), module.Text(t["importance"])
		if key == "" {
			key = "-"
		}
		if rank == "" {
			rank = "-"
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", item.ID, key, item.State, item.Planning, rank, strings.Join(strings.Fields(item.Title), " "))
	}
	return table.Flush()
}
func (out report) print(w io.Writer) {
	if out.Snapshot != "" {
		fmt.Fprintln(w, "snapshot", out.Snapshot)
	}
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
