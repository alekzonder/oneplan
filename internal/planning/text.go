package planning

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/alekzonder/oneplan/pkg/module"
	"gopkg.in/yaml.v3"
)

func (v View) reference(k string) row {
	t := v.task(k)
	return row{Key: k, ID: module.Text(v.Local[k]["id"]), Title: module.Text(t["title"]), Parent: parent(t), State: v.execution(k)}
}

func (v View) location(item row) string {
	var names []string
	seen := map[string]bool{item.Key: true}
	k := v.branchParent(item.Key, v.task(item.Key))
	for k != "" && !seen[k] {
		seen[k] = true
		p := v.reference(k)
		names = append(names, cmp.Or(strings.Join(strings.Fields(p.Title), " "), k))
		k = v.branchParent(k, v.task(k))
	}
	slices.Reverse(names)
	return strings.Join(names, " / ")
}

func (v View) print(w io.Writer, name string, out report, opts options) error {
	if out.Snapshot != "" {
		fmt.Fprintln(w, "Snapshot:", out.Snapshot)
	}
	switch name {
	case "overview":
		available, _ := v.query("ready", "", options{})
		fmt.Fprintf(w, "Ready to start: %d\nTotal tasks: %d\n\nPlanning status\n", len(available.Tasks), out.Counts["total"])
		for _, k := range slices.Sorted(maps.Keys(out.Counts)) {
			if k != "total" {
				fmt.Fprintf(w, "  %-12s %d\n", cmp.Or(k, "unset"), out.Counts[k])
			}
		}
	case "dep cycles":
		if len(out.Cycles) == 0 {
			fmt.Fprintln(w, "No cycles found.")
		}
		for _, cycle := range out.Cycles {
			fmt.Fprintln(w, "Cycle:", strings.Join(cycle, " → "))
		}
	case "dep list":
		found := false
		for _, item := range out.Tasks {
			if len(item.Depends) == 0 {
				continue
			}
			found = true
			fmt.Fprintln(w, item.label())
			for _, k := range item.Depends {
				d := v.reference(k)
				fmt.Fprintf(w, "  ↳ requires %s [%s]\n", d.label(), d.State)
			}
		}
		if !found {
			fmt.Fprintln(w, "No dependencies.")
		}
	case "tree", "dep tree":
		printTree(w, out.Tasks, opts.reverse)
	case "ready":
		if len(out.Tasks) == 0 {
			fmt.Fprintln(w, "No tasks ready.")
		}
		for _, item := range out.Tasks {
			fmt.Fprint(w, item.label())
			if path := v.location(item); path != "" {
				fmt.Fprint(w, "  ·  ", path)
			}
			fmt.Fprintln(w)
			printWarnings(w, item)
		}
	case "blocked":
		v.printBlocked(w, out.Tasks)
	case "explain", "show":
		return v.printDetail(w, out.Tasks[0], name == "show")
	}
	return nil
}

func (item row) displayState() string {
	if status := module.Text(item.Status); status != "" && status != item.State && (item.State == "in_progress" || strings.HasPrefix(item.Key, "project:")) {
		return status
	}
	return item.State
}

func printTree(w io.Writer, items []row, reverse bool) {
	if len(items) == 0 {
		fmt.Fprintln(w, "No tasks.")
		return
	}
	if reverse {
		fmt.Fprintln(w, "Tasks waiting on this dependency")
	}
	// Each depth retains the prefix for the next child.
	prefixes := []string{""}
	last := make([]bool, len(items))
	nextDepth := map[int]bool{}
	for i := len(items) - 1; i >= 0; i-- {
		d := items[i].Depth
		last[i] = !nextDepth[d]
		nextDepth[d] = true
		delete(nextDepth, d+1)
	}
	for i, item := range items {
		d := item.Depth
		prefix := prefixes[d]
		branch, indent := "", ""
		if d > 0 {
			branch, indent = "├─ ", "│  "
			if last[i] {
				branch, indent = "└─ ", "   "
			}
		}
		prefixes = append(prefixes[:d+1], prefix+indent)
		state := cmp.Or(item.displayState(), "unknown")
		if item.Context {
			state += " · context"
		}
		fmt.Fprintf(w, "%s%s%s  [%s]\n", prefix, branch, item.label(), strings.ReplaceAll(state, "_", " "))
	}
}

func printWarnings(w io.Writer, r row) {
	for _, msg := range r.Warnings {
		fmt.Fprintln(w, "  !", msg)
	}
}

func (v View) reasons(w io.Writer, r row) {
	for i, msg := range r.Reasons {
		if dep := r.waits[i]; dep != "" {
			d := v.reference(dep)
			msg = "waits for " + d.label() + " [" + d.State + "]"
			if c := v.Conflicts[dep]; c != "" {
				msg += " · conflict " + c
			}
		} else {
			switch msg {
			case "planning_status is not ready":
				msg = "Planning status is " + cmp.Or(r.Planning, "unset")
			case "execution state is not open":
				msg = "Status is " + strings.ReplaceAll(r.State, "_", " ")
			case "has children":
				msg = "Only tasks without children can enter the queue"
			}
		}
		fmt.Fprintln(w, "  -", msg)
	}
	printWarnings(w, r)
}

func (v View) printBlocked(w io.Writer, items []row) {
	if len(items) == 0 {
		fmt.Fprintln(w, "No tasks excluded from the queue.")
		return
	}
	slices.SortFunc(items, compare)
	var other []row
	for _, item := range items {
		if item.State != "open" || slices.Contains(item.Reasons, "has children") {
			other = append(other, item)
			continue
		}
		fmt.Fprintln(w, item.label())
		v.reasons(w, item)
	}
	if len(other) == 0 {
		return
	}
	if len(other) < len(items) {
		fmt.Fprintln(w)
	}
	fmt.Fprintln(w, "Outside the queue")
	for _, item := range other {
		state := strings.ReplaceAll(item.displayState(), "_", " ")
		if state == "open" {
			state = "parent"
		}
		fmt.Fprintf(w, "  %-12s  %s\n", state, item.label())
		printWarnings(w, item)
	}
}

func (v View) printDetail(w io.Writer, item row, show bool) error {
	fmt.Fprintln(w, item.label())
	if path := v.location(item); path != "" {
		fmt.Fprintln(w, "  In:", path)
	}
	if !show {
		v.printDecision(w, item)
		return nil
	}
	printWarnings(w, item)
	fields := maps.Clone(item.Task)
	for _, field := range []string{"id", "key", "title", "description"} {
		delete(fields, field)
	}
	fmt.Fprintln(w)
	for _, field := range slices.Sorted(maps.Keys(fields)) {
		value := fields[field]
		if field == "depends_on" && validLinks(fields) {
			for _, k := range deps(fields) {
				fmt.Fprintln(w, "  Requires:", v.reference(k).label())
			}
			if len(deps(fields)) == 0 {
				fmt.Fprintln(w, "  Requires: none")
			}
			continue
		}
		if field == "parent" && module.Text(value) != "" {
			fmt.Fprintln(w, "  Parent:", v.reference(module.Text(value)).label())
			continue
		}
		name := strings.ReplaceAll(field, "_", " ")
		if name != "" && name[0] < 128 {
			name = strings.ToUpper(name[:1]) + name[1:]
		}
		data, err := yaml.Marshal(value)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "  %s: %s\n", name, strings.ReplaceAll(strings.TrimSuffix(string(data), "\n"), "\n", "\n    "))
	}
	if body := module.Text(item.Task["description"]); strings.TrimSpace(body) != "" {
		fmt.Fprintln(w, "\n"+strings.Trim(body, "\n"))
	}
	return nil
}

func (v View) printDecision(w io.Writer, item row) {
	if len(item.Path) > 0 {
		var parts []string
		for _, n := range item.Path {
			if n == 0 {
				parts = append(parts, "unassigned")
			} else {
				parts = append(parts, strconv.Itoa(n))
			}
		}
		fmt.Fprintln(w, "  Position:", strings.Join(parts, " / "))
	}
	if item.Ready {
		fmt.Fprintln(w, "Ready to start")
	} else {
		fmt.Fprintln(w, "Not ready")
	}
	v.reasons(w, item)
}
