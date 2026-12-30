package workspace

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/alekzonder/oneplan/internal/planning"
	"github.com/alekzonder/oneplan/pkg/module"
)

type Caller interface {
	Call(string, module.Request) (module.Response, error)
}

func keys[M ~map[string]V, V any](m M) []string { return slices.Sorted(maps.Keys(m)) }
func equal(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
func edges(base, local, remote []string) []string {
	var result = []string{}
	for _, v := range remote {
		if !slices.Contains(base, v) || slices.Contains(local, v) {
			result = append(result, v)
		}
	}
	for _, v := range local {
		if !slices.Contains(base, v) {
			result = append(result, v)
		}
	}
	slices.Sort(result)
	return slices.Compact(result)
}
func set(t Task, f string, v any) {
	if v == nil {
		delete(t, f)
	} else {
		t[f] = v
	}
}
func (w *Workspace) remember(d *Document, e *Entry) {
	e.Path = d.Path
	e.Local = Task{}
	for f, v := range d.Task {
		switch w.Fields[f] {
		case "", "local", "push":
			e.Local[f] = v
		}
	}
}
func (w *Workspace) merge(d *Document, e *Entry, r Record, lost bool) {
	previous := e.Conflicts
	e.Conflicts = map[string]any{}
	for f, mode := range w.Fields {
		if mode == "local" || mode == "push" {
			continue
		}
		b, l, v := e.Base[f], d.Task[f], r.Task[f]
		if _, present := d.Task[f]; !present && (f == "parent" || f == "importance") && !lost {
			set(d.Task, f, v)
			l = v
		}
		if equal(l, v) {
			set(e.Base, f, v)
			continue
		}
		if _, unresolved := previous[f]; lost || unresolved {
			e.Conflicts[f] = v
			continue
		}
		if f == "depends_on" && mode == "bidirectional" {
			if l != nil {
				d.Task[f] = edges(list(b), list(l), list(v))
			}
			set(e.Base, f, v)
			continue
		}
		if equal(l, b) {
			if f == "description" || f == "title" {
				e.Warning = "external text changed; review readiness"
			}
			set(d.Task, f, v)
			set(e.Base, f, v)
		} else if mode == "pull" || !equal(b, v) {
			e.Conflicts[f] = v
		}
	}
	w.remember(d, e)
}
func (w *Workspace) awaiting(k string) bool {
	for _, key := range w.Pending {
		if key == k {
			return true
		}
	}
	return false
}
func (w *Workspace) importOne(k string, r Record) error {
	e, d := w.Entries[k], w.Docs[k]
	if d == nil && e == nil && (!r.Selected || w.awaiting(k)) {
		return nil
	}
	if filepath.Base(k) != k || k == "." || k == ".." || k == "" {
		return fmt.Errorf("invalid key %q", k)
	}
	lost := e == nil && d != nil
	if e == nil {
		e = &Entry{Base: Task{}, Path: "tasks/" + k + ".md"}
		w.Entries[k] = e
	}
	if d == nil {
		if !strings.HasPrefix(e.Path, "tasks/") || filepath.Clean(e.Path) != e.Path || !strings.HasSuffix(e.Path, ".md") {
			return fmt.Errorf("invalid saved path %s", e.Path)
		}
		t := Task{"key": k, "planning_status": "unknown"}
		maps.Copy(t, e.Local)
		for f, m := range w.Fields {
			if m == "pull" || m == "bidirectional" {
				set(t, f, r.Task[f])
			}
		}
		d = &Document{Path: e.Path, Task: t}
		if err := w.assignID(d); err != nil {
			return err
		}
		w.Docs[k] = d
	}
	before := maps.Clone(d.Task)
	if e.Base == nil {
		return fmt.Errorf("missing base for %s", k)
	}
	w.merge(d, e, r, lost)
	if d.original == nil || !equal(before, d.Task) {
		if err := w.save(d); err != nil {
			return err
		}
		w.Log = append(w.Log, "received "+k)
	}
	if len(e.Conflicts) > 0 {
		w.problem(k, fmt.Errorf("conflicts: %v", keys(e.Conflicts)))
	}
	return nil
}
func (w *Workspace) problem(k string, err error) { w.Problems = append(w.Problems, k+": "+err.Error()) }
func (w *Workspace) Pull(c Caller) error {
	known := map[string]bool{}
	for k := range w.Entries {
		known[k] = true
	}
	for k, d := range w.Docs {
		if text(d.Task["key"]) != "" {
			known[k] = true
		}
	}
	res, err := c.Call("pull", module.Request{Keys: keys(known)})
	if err != nil {
		return err
	}
	if res.Partial || res.Records == nil {
		return fmt.Errorf("incomplete snapshot")
	}
	for k := range known {
		if _, ok := res.Records[k]; !ok && res.Missing[k] == "" {
			return fmt.Errorf("missing result for %s", k)
		}
	}
	for _, k := range keys(res.Records) {
		if err := w.importOne(k, res.Records[k]); err != nil {
			return err
		}
	}
	for _, k := range keys(res.Missing) {
		w.problem(k, fmt.Errorf("%s", res.Missing[k]))
	}
	w.Snapshot = Snapshot{time.Now().UTC().Format(time.RFC3339), res.Records, res.Missing}
	if err = w.persist(); err != nil {
		return err
	}
	return w.cache()
}
func (w *Workspace) normalized(d *Document) Task { return w.resolveRefs(d, false) }
func (w *Workspace) resolveRefs(d *Document, short bool) Task {
	t := maps.Clone(d.Task)
	resolve := func(ref string) string {
		if !strings.HasSuffix(ref, ".md") {
			return ref
		}
		path := filepath.Join(filepath.Dir(d.Path), ref)
		for k, doc := range w.Docs {
			if doc.Path == path {
				if short && doc.Task["key"] == nil {
					return text(doc.Task["oneplan_id"])
				}
				return k
			}
		}
		return path
	}
	if t["parent"] != nil {
		t["parent"] = resolve(text(t["parent"]))
	}
	if t["depends_on"] != nil {
		deps := slices.Clone(list(t["depends_on"]))
		for i, s := range deps {
			deps[i] = resolve(s)
		}
		t["depends_on"] = deps
	}
	return t
}
func (w *Workspace) View() planning.View {
	v := planning.View{Aliases: map[string]string{}, Local: map[string]Task{}, Remote: w.Records, Time: w.Time, Warnings: map[string]string{}, Conflicts: map[string]string{}}
	for k, d := range w.Docs {
		id := text(d.Task["oneplan_id"])
		if text(d.Task["key"]) == "" {
			k = id
		}
		v.Aliases[d.Path] = k
		v.Aliases[id] = k
		v.Local[k] = w.resolveRefs(d, true)
		if e := w.Entries[k]; e != nil {
			v.Warnings[k] = e.Warning
			if len(e.Conflicts) > 0 {
				v.Conflicts[k] = fmt.Sprint(keys(e.Conflicts))
			}
		} else if text(d.Task["key"]) != "" {
			v.Conflicts[k] = "missing base"
		}
	}
	return v
}
func (w *Workspace) changes(k string) Task {
	d, e := w.Docs[k], w.Entries[k]
	out := Task{}
	for f, m := range w.Fields {
		if m == "local" || m == "pull" {
			continue
		}
		v, present := d.Task[f]
		if !present || (v == nil && f != "parent" && f != "importance") {
			continue
		}
		if e != nil && equal(v, e.Base[f]) {
			continue
		}
		if f == "depends_on" && e != nil && slices.Equal(sorted(list(v)), sorted(list(e.Base[f]))) {
			continue
		}
		out[f] = v
	}
	return out
}
func sorted(a []string) []string { b := slices.Clone(a); slices.Sort(b); return b }
func get(c Caller, k string) (Record, error) {
	res, err := c.Call("get", module.Request{Keys: []string{k}})
	if err != nil {
		return Record{}, err
	}
	r, ok := res.Records[k]
	if !ok {
		return r, fmt.Errorf("cannot read %s: %s", k, res.Missing[k])
	}
	return r, nil
}
func (w *Workspace) Resolve(c Caller, k, f, side string) error {
	e := w.Entries[k]
	d := w.Docs[k]
	if e == nil || d == nil {
		return fmt.Errorf("unknown key %s", k)
	}
	expected, ok := e.Conflicts[f]
	if !ok {
		return fmt.Errorf("no conflict for %s", f)
	}
	r, err := get(c, k)
	if err != nil {
		return err
	}
	if !equal(expected, r.Task[f]) {
		return fmt.Errorf("remote changed; pull first")
	}
	switch side {
	case "remote":
		set(d.Task, f, expected)
	case "local":
		if w.Fields[f] == "pull" {
			return fmt.Errorf("read-only field")
		}
	default:
		return fmt.Errorf("choose local or remote")
	}
	set(e.Base, f, expected)
	delete(e.Conflicts, f)
	if err = w.save(d); err != nil {
		return err
	}
	return w.persist()
}
