package planning

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/alekzonder/oneplan/pkg/module"
	"github.com/spf13/cobra"
)

func (r report) needsReview() bool {
	return len(r.Tasks) > 0 || len(r.Cycles) > 0 || slices.ContainsFunc(r.OrderDiagnostics, func(d OrderDiagnostic) bool { return d.Pending })
}

type report struct {
	OrderDiagnostics []OrderDiagnostic `json:"order_diagnostics,omitempty"`
	Snapshot         string            `json:"snapshot"`
	Tasks            []row             `json:"tasks"`
	Cycles           [][]string        `json:"cycles,omitempty"`
	Counts           map[string]int    `json:"counts,omitempty"`
}

type options struct {
	status                           string
	before                           time.Time
	projects, roots                  bool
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
			if cmd.Flags().Changed("status-age-over") {
				age, _ := cmd.Flags().GetDuration("status-age-over")
				if age < 0 {
					return fmt.Errorf("status age must be nonnegative")
				}
				opts.before = time.Now().Add(-age)
			}
			key := strings.Join(args, "")
			if resolved := v.Aliases[key]; resolved != "" {
				key = resolved
			}
			if err := v.mode(cmd); err != nil {
				return err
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
					return result.list(out)
				case "graph":
					result.printGraph(out)
				case "check":
					return v.printCheck(out, result)
				default:
					return v.print(out, name, result, opts)
				}
			}
			if err == nil && name == "check" && result.needsReview() {
				return fmt.Errorf("plan needs review")
			}
			return err
		}
		return c
	}
	list := command("list", "List active tasks and drafts")
	list.Flags().StringVar(&opts.status, "status", "", "Filter by exact external status key")
	list.Flags().Duration("status-age-over", 0, "Time in the current status strictly exceeds this duration (e.g. 24h)")
	list.Flags().BoolVar(&opts.completed, "completed", false, "Show completed and cancelled tasks only")
	list.Flags().BoolVar(&opts.all, "all", false, "Include completed and cancelled tasks")
	list.MarkFlagsMutuallyExclusive("completed", "all")
	list.Flags().BoolVar(&opts.projects, "projects", false, "Show working projects only")
	list.Flags().BoolVar(&opts.roots, "roots", false, "Show working projects and standalone roots")
	list.MarkFlagsMutuallyExclusive("projects", "roots")
	tree := command("tree [task]", "Show the task hierarchy")
	tree.Flags().BoolVar(&opts.tracker, "tracker", false, "Use the saved snapshot only")
	tree.Flags().IntVar(&opts.depth, "depth", -1, "Maximum hierarchy depth, counting the root as zero")
	ready := command("ready", "Rank tasks available to start")
	ready.Flags().IntVar(&opts.limit, "limit", 0, "Maximum tasks to return, zero for all")
	chain := command("tree <task>", "Trace blockers")
	chain.Flags().BoolVar(&opts.reverse, "reverse", false, "Follow tasks waiting on this blocker")
	dep := &cobra.Command{Use: "dep", Short: "Inspect or edit dependencies"}
	dep.AddCommand(command("list [task]", "List effective blockers"), chain, command("cycles", "Show dependency and hierarchy cycles"))
	commands := []*cobra.Command{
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
	for _, cmd := range commands {
		if slices.Contains([]string{"list", "ready", "blocked", "graph", "explain"}, cmd.Name()) {
			f := cmd.Flags()
			f.Bool("published", false, "Use the saved selection without drafts")
			f.String("project", "", "Use published members of this project")
			if cmd != list {
				f.Bool("all", false, "Use local tasks including drafts")
				cmd.MarkFlagsMutuallyExclusive("all", "published")
				cmd.MarkFlagsMutuallyExclusive("all", "project")
			}
		}
	}
	return commands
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
	tasks := v.merged(opts.tracker || v.published())
	if opts.tracker {
		v.Config.PublishedOnly = true
	}
	v.branches = v.rankedBranches(tasks)
	v.positions = v.externalPositions()
	parents := v.children()
	if slices.Contains([]string{"ready", "blocked", "show"}, name) {
		tasks = v.Local
	}
	if name == "explain" && (v.Local[key] != nil || v.Remote[key].Task != nil || v.Missing[key] != "") {
		out.Tasks = append(out.Tasks, v.assess(key, parents))
		return out, nil
	}
	if key != "" && tasks[key] == nil {
		return out, fmt.Errorf("unknown task %q", key)
	}
	switch name {
	case "graph":
		return v.graph(tasks, parents, key), nil
	case "check", "dep cycles":
		if name == "check" {
			out.OrderDiagnostics = v.OrderDiagnostics
		}
		out.Cycles = Cycles(tasks)
		if name == "dep cycles" {
			return out, nil
		}
	case "overview":
		out.Counts = map[string]int{"total": 0}
		for k, l := range v.Local {
			if strings.HasPrefix(k, "project:") {
				continue
			}
			out.Counts["total"]++
			out.Counts[module.Text(l["planning_status"])]++
		}
		return out, nil
	case "tree", "dep tree":
		out.Tasks = v.tree(tasks, key, name == "dep tree", opts)
		return out, nil
	}
	out.Tasks = v.rows(name, key, opts, tasks, parents)
	if name == "ready" || name == "list" {
		slices.SortFunc(out.Tasks, compare)
		if opts.limit > 0 {
			out.Tasks = out.Tasks[:min(opts.limit, len(out.Tasks))]
		}
	}
	return out, nil
}

func (v View) rows(name, key string, opts options, tasks map[string]module.Task, parents map[string]children) []row {
	rows := []row{}
	for _, k := range slices.Sorted(maps.Keys(tasks)) {
		if key != "" && k != key {
			continue
		}
		if strings.HasPrefix(k, "project:") && name != "show" && name != "list" {
			continue
		}
		item := v.assess(k, parents)
		switch name {
		case "list":
			if !v.listed(item, opts) {
				continue
			}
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
			if item.Context || item.Ready != (name == "ready") {
				continue
			}
		}
		rows = append(rows, item)
	}
	return rows
}

func (r row) enteredBefore(cutoff time.Time) bool {
	started, err := time.Parse(time.RFC3339Nano, module.Text(r.StatusStartTime))
	return err == nil && started.Before(cutoff)
}

func (v View) listed(item row, opts options) bool {
	if opts.status != "" && module.Text(item.Status) != opts.status || !opts.before.IsZero() && !item.enteredBefore(opts.before) {
		return false
	}
	k := item.Key
	if strings.HasPrefix(k, "project:") {
		return (opts.projects || opts.roots) && v.branches[k] && (v.Config.Project == 0 || k == fmt.Sprint("project:", v.Config.Project))
	}
	if v.Local[k] == nil || item.Context {
		return false
	}
	if opts.projects || opts.roots {
		return item.Parent == "" && (v.projectRoot(k) || opts.roots && item.Standalone)
	}
	return true
}

func (v View) archived(item row) bool {
	// A clone has completion timestamps before it has a verified snapshot.
	if item.State == "unknown" && !v.draft(item.Key) {
		return v.Local[item.Key]["completed_at"] != nil
	}
	return completed(item.State)
}

func (v View) needsReview(item *row) bool {
	issues := append(slices.Clone(item.Warnings), item.issues...)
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
	ranks := map[string]row{}
	parents := v.children()
	for _, k := range keys {
		item := v.assess(k, parents)
		ranks[k] = item
		if opts.reverse {
			for _, dep := range item.Depends {
				children[dep] = append(children[dep], k)
			}
			continue
		}
		p := v.branchParent(k, tasks[k])
		if tasks[p] == nil {
			p = ""
		}
		children[p] = append(children[p], k)
	}
	for _, siblings := range children {
		slices.SortFunc(siblings, func(a, b string) int { return compare(ranks[a], ranks[b]) })
	}
	seen := map[string]bool{}
	rows := []row{}
	var visit func(string, int)
	visit = func(k string, depth int) {
		if seen[k] {
			return
		}
		seen[k] = true
		if strings.HasPrefix(k, "project:") && !v.branches[k] {
			return
		}
		item, ok := ranks[k]
		if !ok {
			item = v.assess(k, parents)
		}
		item.Depth = depth
		r := v.Remote[k]
		item.Context = !r.Selected && !r.Descendant && (opts.tracker || v.Local[k] == nil)
		if opts.tracker {
			item.Planning = ""
		}
		next := children[k]
		if dependencies && !opts.reverse {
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

func (out report) list(w io.Writer) error {
	if len(out.Tasks) == 0 {
		_, err := fmt.Fprintln(w, "No tasks.")
		return err
	}
	table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "ID\tKEY\tSTATUS\tPLANNING\tIMPORTANCE\tTITLE")
	for _, item := range out.Tasks {
		key, rank := item.Key, "-"
		if item.Importance != nil {
			rank = fmt.Sprint(*item.Importance)
		}
		if strings.HasPrefix(item.Key, "project:") && rank == "-" {
			rank = "unassigned"
		}
		if item.draft {
			key = "-"
		}

		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\n", item.ID, key, item.displayState(), item.Planning, rank, strings.Join(strings.Fields(item.Title), " "))
	}
	return table.Flush()
}
