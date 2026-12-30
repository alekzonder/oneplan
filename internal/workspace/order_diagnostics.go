package workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/alekzonder/oneplan/internal/planning"
)

func (e *Entry) score() any {
	if current, ok := e.Conflicts["importance"]; ok {
		return current
	}
	return e.Base["importance"]
}

func (w *Workspace) scores(local []string) (map[string]int, []planning.OrderDiagnostic) {
	values := map[string]int{}
	byValue := map[int][]string{}
	var missing, malformed, outside []string
	for _, k := range local {
		raw := w.Entries[k].score()
		n, err := strconv.Atoi(text(raw))
		switch {
		case raw == nil:
			missing = append(missing, k)
		case err != nil:
			malformed = append(malformed, k)
		default:
			if n < w.Order.Min || n > w.Order.Max {
				outside = append(outside, k)
			}
			values[k] = n
			byValue[n] = append(byValue[n], k)
		}
	}
	var issues []planning.OrderDiagnostic
	add := func(kind, msg string, affected []string) {
		if len(affected) > 0 {
			issues = append(issues, planning.OrderDiagnostic{Kind: kind, Keys: affected, Message: msg + " on " + strings.Join(affected, ", ")})
		}
	}
	add("missing", "Missing importance", missing)
	add("malformed", "Malformed importance", malformed)
	add("out_of_range", fmt.Sprintf("Importance outside %d..%d", w.Order.Min, w.Order.Max), outside)
	for _, k := range local {
		n := values[k]
		if affected := byValue[n]; len(affected) > 1 && affected[0] == k {
			add("duplicate", fmt.Sprintf("Duplicate importance %d", n), affected)
		}
	}
	return values, issues
}

func (w *Workspace) orderDiagnostics() []planning.OrderDiagnostic {
	groups := map[string][]string{}
	for k, e := range w.Entries {
		if e.Visible && w.Docs[k] != nil && !w.closed(k) {
			g := w.group(k)
			groups[g] = append(groups[g], k)
		}
	}
	var out []planning.OrderDiagnostic
	for _, g := range keys(groups) {
		local := groups[g]
		slices.SortFunc(local, w.byPosition)
		var issues []planning.OrderDiagnostic
		if w.Order != nil {
			_, issues = w.scores(local)
		}
		var issue string
		pending := false
		for _, k := range local {
			e := w.Entries[k]
			_, conflict := e.Conflicts["importance"]
			pending = pending || e.Target != nil || conflict || e.OrderIssue != ""
			if e.OrderIssue != "" {
				issue = e.OrderIssue
				break
			}
		}
		if issue != "" && len(issues) == 0 {
			issues = []planning.OrderDiagnostic{{Kind: "unsupported", Keys: local, Message: issue}}
		}
		if len(issues) == 0 {
			continue
		}
		var rows []planning.OrderRow
		var header strings.Builder
		if pending {
			fmt.Fprintf(&header, "Order under %s remains local\n", g)
		} else {
			fmt.Fprintf(&header, "Order warning under %s\n", g)
		}
		for _, k := range local {
			row := planning.OrderRow{Position: rank(w.Docs[k]), Key: k, Value: w.Entries[k].score()}
			rows = append(rows, row)
			fmt.Fprintf(&header, "  %d  %s  %s\n", row.Position, k, display(row.Value))
		}
		for _, d := range issues {
			d.Group, d.Local, d.Pending = g, rows, pending
			d.Message = header.String() + d.Message
			out = append(out, d)
		}
	}
	return out
}
