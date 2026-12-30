package planning

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

func (r row) label() string {
	key := r.Key
	if r.ID != "" && r.ID != key {
		key = r.ID + " (" + key + ")"
	}
	title := strings.Join(strings.Fields(r.Title), " ")
	if title == "" {
		return key
	}
	return key + "  " + title
}

func (v View) printCheck(w io.Writer, out report) error {
	for _, d := range out.OrderDiagnostics {
		fmt.Fprintln(w, d.Message)
	}
	if !out.needsReview() {
		if len(out.OrderDiagnostics) > 0 {
			return nil
		}
		fmt.Fprintln(w, "No issues found.")
		return nil
	}
	for _, cycle := range out.Cycles {
		fmt.Fprintln(w, "Cycle:", strings.Join(cycle, " → "))
	}
	for i, item := range out.Tasks {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintln(w, item.label())
		for _, msg := range item.issues {
			fmt.Fprintln(w, "  -", msg)
		}
		if change, ok := v.Layout[item.Key]; ok {
			change.Print(w)
		}
	}
	if len(v.Layout) > 0 {
		return fmt.Errorf("\nPreview: oneplan organize --dry-run\nApply:   oneplan organize")
	}
	return fmt.Errorf("check failed. Review the issues above")
}

func (out report) printGraph(w io.Writer) {
	if len(out.Tasks) == 0 {
		fmt.Fprintln(w, "No tasks.")
		return
	}
	if out.Snapshot != "" {
		fmt.Fprintln(w, "Snapshot:", out.Snapshot)
	}
	items := map[string]row{}
	for _, item := range out.Tasks {
		items[item.Key] = item
	}
	stage := -1
	for i, item := range out.Tasks {
		if stage != item.Stage {
			if i > 0 {
				fmt.Fprintln(w)
			}
			stage = item.Stage
			if stage == 0 {
				fmt.Fprintln(w, "Unresolved dependencies")
			} else {
				fmt.Fprintln(w, "Stage", stage)
			}
		}
		fmt.Fprintf(w, "  %-12s  %s\n", item.graphStatus(items), item.label())
		for _, k := range item.Depends {
			dep := items[k]
			fmt.Fprintf(w, "      ↳ requires %s [%s]\n", dep.label(), dep.graphStatus(items))
		}
		for _, msg := range item.Warnings {
			fmt.Fprintln(w, "      !", msg)
		}
	}
	for _, cycle := range out.Cycles {
		fmt.Fprintln(w, "Cycle:", strings.Join(cycle, " → "))
	}
}

func (r row) graphStatus(items map[string]row) string {
	state := strings.ReplaceAll(r.State, "_", " ")
	if r.Ready {
		return "ready"
	}
	if r.Context && r.State != "unknown" {
		return state + " (context)"
	}
	if r.State == "open" {
		for _, dep := range r.Depends {
			if s := items[dep].State; s != "closed" && s != "done" {
				return "blocked"
			}
		}
	}
	return state
}

func (change Change) Print(w io.Writer) {
	from, to := change.From, change.To
	switch {
	case from == to:
		fmt.Fprintln(w, "  Update metadata in", from)
	case filepath.Dir(from) == filepath.Dir(to):
		fmt.Fprintf(w, "  Rename %s → %s\n", filepath.Base(from), filepath.Base(to))
	default:
		fmt.Fprintf(w, "  Move from  %s\n         to  %s\n", from, to)
	}
}
