package workspace

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func (w *Workspace) ID(s string) string {
	if d := w.ids[s]; d != nil && text(d.Task["key"]) != "" {
		return text(d.Task["key"])
	}
	return s
}

func (w *Workspace) Edit(op, key string, fields Task) error {
	var d *Document
	if op == "create" {
		d = &Document{Task: Task{"title": key, "type": "task", "status": "open", "planning_status": "draft", "description": ""}}
		if err := w.assignID(d); err != nil {
			return err
		}
		key = text(d.Task["id"])
		w.created = key
		w.Docs[key] = d
	} else {
		key = w.ID(key)
		d = w.Docs[key]
		if d == nil {
			return fmt.Errorf("unknown task %s", key)
		}
		if op == "edit" {
			return w.openEditor(d)
		}
		if len(fields) == 0 {
			return fmt.Errorf("provide a field to update")
		}
		if fields["importance"] != nil {
			w.explicit[key] = true
		}
	}
	for f, v := range fields {
		switch f {
		case "as_project":
			if v == false {
				delete(d.Task, f)
				continue
			}
		case "parent":
			if text(v) == "" {
				if d.Task["key"] != nil {
					d.Task[f] = nil
				} else {
					delete(d.Task, f)
				}
				continue
			}
		case "planning_status":
			if !slices.Contains([]string{"unknown", "idea", "plan", "draft", "wait", "review", "ready"}, text(v)) {
				return fmt.Errorf("invalid planning status")
			}
			if e := w.Entries[key]; e != nil {
				e.Warning = ""
			}
		}
		d.Task[f] = v
	}
	return w.Organize(false)
}

func (w *Workspace) openEditor(d *Document) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		return fmt.Errorf("set EDITOR or edit %s directly", d.Path)
	}
	cmd := exec.Command(editor, filepath.Join(w.root.Name(), d.Path))
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if err := w.scan(); err != nil {
		return err
	}
	return w.Organize(false)
}

func (w *Workspace) Dep(op, a, b string) error {
	a = w.ID(a)
	d := w.Docs[a]
	if d == nil {
		return fmt.Errorf("unknown task %s", a)
	}
	if !validReference(b) || a == w.ID(b) {
		return fmt.Errorf("expected a different task ID or key")
	}
	deps := list(d.Task["depends_on"])
	if d.Task["depends_on"] == nil {
		if r := w.Records[a]; r.Task != nil {
			deps = list(r.Task["depends_on"])
		} else if e := w.Entries[a]; e != nil {
			deps = list(e.Base["depends_on"])
		} else if text(d.Task["key"]) != "" {
			return fmt.Errorf("missing dependency base; run pull")
		}
	}
	deps = slices.DeleteFunc(slices.Clone(deps), func(s string) bool { return w.ID(s) == w.ID(b) })
	if op == "add" {
		deps = append(deps, b)
	}
	return w.Edit("update", a, Task{"depends_on": deps})
}

func rank(d *Document) int { n, _ := strconv.Atoi(text(d.Task["importance"])); return n }
func (w *Workspace) Move(key, position, target string) error {
	key = w.ID(key)
	target = w.ID(target)
	if w.Docs[key] == nil || w.closed(key) || w.personal(key) {
		return fmt.Errorf("expected active task")
	}
	var group []string
	for k := range w.Docs {
		if k != key && !w.closed(k) && w.group(k) == w.group(key) {
			group = append(group, k)
		}
	}
	slices.SortFunc(group, w.byPosition)
	i := slices.Index(group, target)
	switch position {
	case "first":
		i = 0
	case "last":
		i = len(group)
	case "before", "after":
		if i < 0 {
			return fmt.Errorf("expected sibling")
		}
		if position == "after" {
			i++
		}
	default:
		return fmt.Errorf("choose --first, --last, --before or --after")
	}
	return w.Edit("update", key, Task{"importance": i + 1})
}

func (w *Workspace) transition(op, k string, recursive bool) error {
	k = w.ID(k)
	d := w.Docs[k]
	if d == nil {
		return fmt.Errorf("unknown task %s", k)
	}
	if op == "expand" {
		w.expanded[k] = true
		return w.Organize(false)
	}
	if (op == "reopen") != w.closed(k) {
		return fmt.Errorf("cannot %s task in state %s", op, text(d.Task["status"]))
	}
	targets := []string{k}
	if op == "done" || op == "cancel" {
		children := map[string][]string{}
		for child, t := range w.Docs {
			p := w.ID(text(t.Task["parent"]))
			children[p] = append(children[p], child)
		}
		seen := map[string]bool{k: true}
		for i := 0; i < len(targets); i++ {
			for _, child := range children[targets[i]] {
				if seen[child] {
					return fmt.Errorf("parent cycle at %s", child)
				}
				seen[child] = true
				if !recursive && !w.closed(child) {
					return fmt.Errorf("active child %s; use --recursive", child)
				}
				targets = append(targets, child)
			}
		}
	}
	for _, key := range targets {
		if key != k && w.closed(key) {
			continue
		}
		t := w.Docs[key].Task
		if text(t["key"]) != "" {
			return fmt.Errorf("%s: status is managed externally", key)
		}
		t["status"] = map[string]string{"start": "in_progress", "done": "done", "cancel": "cancelled", "reopen": "open"}[op]
	}
	return w.Organize(false)
}

func normalizeSlug(title string) string {
	const russian = "абвгдеёжзийклмнопрстуфхцчшщъыьэюя"
	letters := []string{"a", "b", "v", "g", "d", "e", "yo", "zh", "z", "i", "y", "k", "l", "m", "n", "o", "p", "r", "s", "t", "u", "f", "kh", "ts", "ch", "sh", "shch", "", "y", "", "e", "yu", "ya"}
	var out strings.Builder
	gap := false
	for _, c := range strings.ToLower(title) {
		var part string
		switch {
		case c >= 'a' && c <= 'z' || c >= '0' && c <= '9':
			part = string(c)
		case strings.ContainsRune(russian, c):
			part = letters[strings.IndexRune(russian, c)/2]
		default:
			gap = true
			continue
		}
		if part == "" {
			continue
		}
		if gap && out.Len() > 0 {
			out.WriteByte('-')
		}
		out.WriteString(part)
		gap = false
		if out.Len() >= 72 {
			break
		}
	}
	return out.String()
}
