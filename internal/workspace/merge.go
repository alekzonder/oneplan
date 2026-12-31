package workspace

import (
	"encoding/json"
	"fmt"
	"maps"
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
	e.Local = Task{"importance": d.Task["importance"]}
	for f, v := range d.Task {
		switch w.Fields[f] {
		case "", "local", "push":
			e.Local[f] = v
		}
	}
}
func (w *Workspace) merge(d *Document, e *Entry, r Record, lost bool) {
	local := w.normalized(d)
	previous := e.Conflicts
	e.Conflicts = map[string]any{}
	if v, ok := previous["importance"]; ok {
		e.Conflicts["importance"] = v
	}
	for f, mode := range w.Fields {
		if mode == "local" || mode == "push" || localField(f) {
			continue
		}
		b, l, v := e.Base[f], local[f], r.Task[f]
		_, unresolved := previous[f]
		if _, present := d.Task[f]; !present && f == "parent" && !lost && !unresolved {
			set(d.Task, f, v)
			l = v
		}
		if equal(l, v) || f == "depends_on" && slices.Equal(sorted(list(l)), sorted(list(v))) {
			set(e.Base, f, v)
			continue
		}
		if lost || unresolved {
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
	if w.ids[k] != nil || d != nil && text(d.Task["key"]) != k {
		return fmt.Errorf("key %s matches a local id", k)
	}
	if d == nil && e == nil && (!r.Selected && !r.Descendant || w.awaiting(k)) {
		return nil
	}
	if !validReference(k) {
		return fmt.Errorf("invalid key %q", k)
	}
	lost := e == nil && d != nil
	if e == nil {
		e = &Entry{Base: Task{}, cloned: lost}
		w.Entries[k] = e
	}
	if d == nil {
		t := Task{"key": k, "planning_status": "unknown"}
		maps.Copy(t, e.Local)
		for f, m := range w.Fields {
			if !localField(f) && (m == "pull" || m == "bidirectional") {
				set(t, f, r.Task[f])
			}
		}
		d = &Document{Task: t}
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
		w.Log = append(w.Log, "received "+k)
	}
	if len(e.Conflicts) > 0 {
		w.problem(k, fmt.Errorf("conflicts: %v", keys(e.Conflicts)))
	}
	return nil
}
func (w *Workspace) problem(k string, err error) { w.Problems = append(w.Problems, k+": "+err.Error()) }
func (w *Workspace) knownKeys() map[string]bool {
	known := map[string]bool{}
	for k := range w.Entries {
		known[k] = true
	}
	for k, d := range w.Docs {
		t := w.normalized(d)
		if text(t["key"]) != "" {
			known[k] = true
		}
		refs := slices.Clone(list(t["depends_on"]))
		if p := text(t["parent"]); p != "" {
			refs = append(refs, p)
		}
		for _, ref := range refs {
			if w.Docs[ref] == nil && validReference(ref) && !shortID.MatchString(ref) {
				known[ref] = true
			}
		}
	}
	return known
}
func (w *Workspace) Pull(c Caller) error { return w.pull(c, false) }
func (w *Workspace) pull(c Caller, dry bool) error {
	known := w.knownKeys()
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
	changed := w.changedGroups(res.Records)
	w.markDepartures(changed, res.Records)
	working := w.workProjects(res.Records)
	for _, k := range keys(res.Records) {
		if projectRecord(k) {
			if !w.personal(k) && (working[k] || w.Docs[k] != nil) {
				if err := w.importProject(k, res.Records[k]); err != nil {
					return err
				}
			}
			continue
		}
		if err := w.importOne(k, res.Records[k]); err != nil {
			return err
		}
	}
	for _, k := range keys(res.Missing) {
		w.Log = append(w.Log, fmt.Sprintf("%s unavailable: %s", k, res.Missing[k]))
	}
	for k, r := range res.Records {
		if e := w.Entries[k]; e != nil && (r.State == "closed" || r.State == "cancelled") {
			e.Visible = false
		}
	}
	w.Snapshot = Snapshot{Time: time.Now().UTC().Format(time.RFC3339), Records: res.Records, Missing: res.Missing, Scale: w.Order}
	w.pulling = true
	defer func() { w.pulling = false }()
	if err = w.Organize(dry); err != nil || dry {
		return err
	}
	return w.cache()
}
func localField(f string) bool {
	switch f {
	case "id", "slug", "planning_status", "importance", "completed_at", "as_project", "status_start_time":
		return true
	}
	return false
}
func (w *Workspace) normalized(d *Document) Task {
	t := maps.Clone(d.Task)
	if t["parent"] != nil {
		t["parent"] = w.ID(text(t["parent"]))
	}
	if t["depends_on"] != nil {
		deps := slices.Clone(list(t["depends_on"]))
		for i, s := range deps {
			deps[i] = w.ID(s)
		}
		t["depends_on"] = deps
	}
	return t
}
func (w *Workspace) View() planning.View {
	v := planning.View{Config: w.config, Missing: w.Missing, Order: w.Scale, Aliases: map[string]string{}, Local: map[string]Task{}, Remote: w.Records, Time: w.Time, Warnings: map[string]string{}, Conflicts: map[string]string{}}
	for k, d := range w.Docs {
		v.Aliases[text(d.Task["id"])] = k
		v.Local[k] = w.normalized(d)
		if e := w.Entries[k]; e != nil {
			v.Warnings[k] = e.Warning
			if len(e.Conflicts) > 0 {
				v.Conflicts[k] = fmt.Sprint(keys(e.Conflicts))
			}
		} else if text(d.Task["key"]) != "" && !projectRecord(k) {
			v.Conflicts[k] = "missing base"
		}
	}
	for k, msg := range w.issues {
		v.Warnings[k] = strings.TrimSpace(v.Warnings[k] + " " + msg)
	}
	return v
}
func (w *Workspace) changes(k string) Task {
	if projectRecord(k) {
		return nil
	}
	d, e := w.Docs[k], w.Entries[k]
	out := Task{}
	if e != nil && e.Target != nil && e.OrderIssue == "" && !equal(*e.Target, e.Base["importance"]) {
		if _, blocked := e.Conflicts["importance"]; !blocked {
			out["importance"] = *e.Target
		}
	}
	t := w.normalized(d)
	for f, m := range w.Fields {
		if m == "local" || m == "pull" || localField(f) || f == "status" || f == "priority" {
			continue
		}
		v, present := t[f]
		if !present || (v == nil && f != "parent") {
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
	if !ok || res.Partial {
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
	if f == "importance" {
		return w.resolveOrder(c, k, side)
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
		if f == "parent" && d.Task[f] == nil {
			d.Task[f] = nil
		}
		if w.Fields[f] == "pull" {
			return fmt.Errorf("read-only field")
		}
	default:
		return fmt.Errorf("choose local or remote")
	}
	set(e.Base, f, expected)
	delete(e.Conflicts, f)
	return w.Organize(false)
}
