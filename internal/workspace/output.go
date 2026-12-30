package workspace

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

func (w *Workspace) label(k string) string {
	d := w.Docs[k]
	if d == nil {
		return k
	}
	id := text(d.Task["id"])
	if id != k {
		id += " (" + k + ")"
	}
	return id + "  " + strings.Join(strings.Fields(text(d.Task["title"])), " ")
}

func (w *Workspace) printReport(out io.Writer, items []Task, diff, blocked bool) {
	if w.Time != "" {
		fmt.Fprintln(out, "Snapshot:", w.Time)
	} else {
		fmt.Fprintln(out, "Not synchronized yet.")
	}
	var drafts []string
	for _, item := range items {
		k := text(item["task"])
		switch {
		case item["pending"] != nil:
			fmt.Fprintln(out, "Pending publication:", item["pending"], text(item["key"]))
		case item["restore"] != nil:
			fmt.Fprintln(out, "Missing file:", item["restore"], "· run oneplan pull to restore")
		case item["state"] == "draft":
			drafts = append(drafts, k)
		default:
			fmt.Fprintln(out, w.label(k))
			for _, field := range []string{"state", "missing", "warning", "selection", "order_issue"} {
				if msg := text(item[field]); msg != "" {
					fmt.Fprintf(out, "  %s: %s\n", strings.ReplaceAll(field, "_", " "), msg)
				}
			}
			printFields(out, item, diff)
		}
	}
	if !blocked && len(items) == len(drafts) && len(w.preview) == 0 {
		fmt.Fprintln(out, "No changes to published tasks.")
	}
	if len(drafts) > 0 {
		fmt.Fprintf(out, "Local drafts (%d) · excluded from push\n", len(drafts))
		if !diff {
			for _, k := range drafts {
				fmt.Fprintln(out, " ", w.label(k))
			}
		}
	}
	if len(w.preview) > 0 {
		fmt.Fprintln(out, "Pending layout changes · run oneplan organize")
	}
}

func printFields(out io.Writer, item Task, diff bool) {
	push, _ := item["push"].(Task)
	conflicts, _ := item["conflicts"].(map[string]any)
	base, _ := item["base"].(Task)
	local, _ := item["local"].(Task)
	for _, field := range keys(conflicts) {
		fmt.Fprintln(out, "  Conflict:", field)
		if diff {
			fmt.Fprintln(out, "    Base:  ", display(base[field]))
			if field == "importance" {
				fmt.Fprintln(out, "    Local position:", display(local[field]))
			} else {
				fmt.Fprintln(out, "    Local: ", display(local[field]))
			}
			fmt.Fprintln(out, "    Remote:", display(conflicts[field]))
		}
	}
	for _, field := range keys(push) {
		if _, conflict := conflicts[field]; conflict {
			continue
		}
		if diff {
			fmt.Fprintf(out, "  %s: %s → %s\n", field, display(base[field]), display(push[field]))
		} else {
			fmt.Fprintln(out, "  Changed:", field)
		}
	}
}

func display(value any) string {
	if value == nil {
		return "(unset)"
	}
	if s, ok := value.(string); ok && s != "" {
		return strings.ReplaceAll(s, "\n", "\n            ")
	}
	data, err := json.Marshal(value)
	if err != nil {
		return text(value)
	}
	return string(data)
}
