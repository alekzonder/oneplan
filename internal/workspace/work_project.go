package workspace

import (
	"fmt"
	"strings"

	"github.com/alekzonder/oneplan/internal/planning"
)

func projectRecord(k string) bool { return strings.HasPrefix(k, "project:") }

func (w *Workspace) personal(k string) bool {
	return w.config.PersonalProject > 0 && projectRecord(k) && k == fmt.Sprint("project:", w.config.PersonalProject)
}

// Task membership stays separate from parent links on the wire.
func (w *Workspace) groupFor(k string, t Task) string {
	if w.personal(k) {
		return "personal"
	}
	if p := text(t["parent"]); p != "" {
		return w.ID(p)
	}
	if t["type"] == "project" || w.Docs[k] != nil && w.Docs[k].Task["as_project"] == true {
		return "projects"
	}
	if p := planning.WorkProject(t, w.config.PersonalProject); p != "" {
		return p
	}
	return "tasks"
}

func (w *Workspace) layoutParent(k string) string {
	t := w.Docs[k].Task
	if p := text(t["parent"]); p != "" {
		return w.ID(p)
	}
	if g := w.group(k); projectRecord(g) && w.Docs[g] != nil {
		return g
	}
	return ""
}

func (w *Workspace) workProjects(records map[string]Record) map[string]bool {
	active := map[string]bool{}
	seen := map[string]bool{}
	for k, r := range records {
		if !r.Selected && !r.Descendant {
			continue
		}
		for k != "" && !seen[k] {
			seen[k] = true
			t := records[k].Task
			if p := text(t["parent"]); p != "" {
				k = p
				continue
			}
			if g := w.groupFor(k, t); projectRecord(g) {
				active[g] = true
			}
			break
		}
	}
	return active
}

// Tracker project metadata is read-only. Its Markdown body and position are local.
func (w *Workspace) importProject(k string, r Record) error {
	if _, err := planning.ParseProject(k); err != nil {
		return err
	}
	d := w.Docs[k]
	if d == nil {
		d = &Document{Task: Task{"key": k, "description": ""}}
		if err := w.assignID(d); err != nil {
			return err
		}
		w.Docs[k] = d
	}
	d.Task["type"] = "project"
	if title := text(r.Task["title"]); title != "" {
		d.Task["title"] = title
	}
	if d.Task["title"] == nil {
		d.Task["title"] = k
	}
	set(d.Task, "status", r.Task["status"])
	return nil
}

func validateProject(k string, t Task) error {
	if projectRecord(k) && (t["type"] != "project" || text(t["parent"]) != "") {
		return fmt.Errorf("invalid project document")
	}
	if v, ok := t["as_project"]; ok {
		if _, valid := v.(bool); !valid {
			return fmt.Errorf("as_project must be a boolean")
		}
		if v == true && (text(t["parent"]) != "" || projectRecord(k)) {
			return fmt.Errorf("as_project requires a root task")
		}
	}
	return nil
}
