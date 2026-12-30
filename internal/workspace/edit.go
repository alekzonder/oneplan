package workspace

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var slug = regexp.MustCompile(`[^\pL\pN_-]+`)

func (w *Workspace) ID(s string) string {
	if d := w.ids[s]; d != nil {
		if key := text(d.Task["key"]); key != "" {
			return key
		}
		return d.Path
	}
	path := strings.TrimPrefix(filepath.Clean(s), ".oneplan/")
	if abs, err := filepath.Abs(s); err == nil {
		if rel, err := filepath.Rel(w.root.Name(), abs); err == nil && strings.HasPrefix(rel, "tasks/") {
			path = rel
		}
	}
	for k, d := range w.Docs {
		if d.Path == path {
			return k
		}
	}
	return s
}
func (w *Workspace) ref(d *Document, key string) string {
	k := w.ID(key)
	if target := w.Docs[k]; target != nil && target.Task["key"] == nil {
		if path, err := filepath.Rel(filepath.Dir(d.Path), target.Path); err == nil {
			return "./" + path
		}
	}
	return k
}
func (w *Workspace) Edit(op, key string, fields Task) error {
	var d *Document
	if op == "create" {
		name := strings.Trim(slug.ReplaceAllString(strings.ToLower(key), "-"), "-")
		if name == "" {
			return fmt.Errorf("provide a title with letters or digits")
		}
		d = &Document{Path: "tasks/" + name + ".md", Task: Task{"title": key, "type": "task", "planning_status": "draft", "description": ""}}
	} else {
		key = w.ID(key)
		d = w.Docs[key]
		if d == nil {
			return fmt.Errorf("unknown task %s", key)
		}
		if op == "edit" {
			editor := os.Getenv("EDITOR")
			if editor == "" {
				return fmt.Errorf("set EDITOR or edit %s directly", d.Path)
			}
			cmd := exec.Command(editor, filepath.Join(w.root.Name(), d.Path))
			cmd.Stdin = os.Stdin
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			return cmd.Run()
		}
		if len(fields) == 0 {
			return fmt.Errorf("provide a field to update")
		}
	}
	for f, v := range fields {
		switch f {
		case "parent":
			if text(v) == "" {
				v = nil
			} else {
				v = w.ref(d, text(v))
			}
		case "importance":
			if n := v.(int); n < 0 || n > 110 {
				return fmt.Errorf("importance must be 0..110")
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
	if op == "create" {
		if err := w.assignID(d); err != nil {
			return err
		}
		w.created = text(d.Task["oneplan_id"])
		if _, err := w.root.Lstat(d.Path); err == nil {
			d.Path = strings.TrimSuffix(d.Path, ".md") + "-" + text(d.Task["oneplan_id"]) + ".md"
		}
	}
	if err := w.save(d); err != nil {
		return err
	}
	w.Log = append(w.Log, text(d.Task["oneplan_id"])+"  "+d.Path)
	if e := w.Entries[key]; e != nil {
		w.remember(d, e)
		return w.persist()
	}
	return nil
}
func (w *Workspace) Dep(op, a, b string) error {
	a = w.ID(a)
	d := w.Docs[a]
	if d == nil {
		return fmt.Errorf("unknown task %s", a)
	}
	if a == w.ID(b) {
		return fmt.Errorf("self dependency")
	}
	ref := w.ref(d, b)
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
	deps = slices.DeleteFunc(slices.Clone(deps), func(s string) bool { return s == ref || strings.TrimPrefix(s, "./") == strings.TrimPrefix(ref, "./") })
	if op == "add" {
		deps = append(deps, ref)
	}
	return w.Edit("update", a, Task{"depends_on": deps})
}
func rank(d *Document) int { n, _ := strconv.Atoi(text(d.Task["importance"])); return n }
func (w *Workspace) Move(key, position, target string) error {
	key = w.ID(key)
	target = w.ID(target)
	d := w.Docs[key]
	if d == nil || rank(d) >= 100 {
		return fmt.Errorf("expected ordinary task")
	}
	parent := text(w.normalized(d)["parent"])
	var group []string
	for _, k := range keys(w.Docs) {
		other := w.Docs[k]
		if k != key && rank(other) < 100 && text(w.normalized(other)["parent"]) == parent && equal(other.Task["projects"], d.Task["projects"]) {
			group = append(group, k)
		}
	}
	if len(group) >= 99 {
		return fmt.Errorf("no ordinary ranks remaining")
	}
	slices.SortStableFunc(group, func(a, b string) int { return rank(w.Docs[b]) - rank(w.Docs[a]) })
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
	for j, k := range slices.Insert(group, i, key) {
		if rank(w.Docs[k]) == 99-j {
			continue
		}
		if err := w.Edit("update", k, Task{"importance": 99 - j}); err != nil {
			return err
		}
	}
	return nil
}
func (w *Workspace) Archive(project string) error {
	if !filepath.IsLocal(project) || filepath.Base(project) != project || project == "." {
		return fmt.Errorf("invalid project name")
	}
	path := "projects/" + project
	info, err := w.root.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("expected project directory")
	}
	if err = w.root.MkdirAll("archive/projects", 0700); err != nil {
		return err
	}
	dst := "archive/" + path
	if _, err = w.root.Lstat(dst); !os.IsNotExist(err) {
		return fmt.Errorf("destination exists or inaccessible")
	}
	return w.root.Rename(path, dst)
}
