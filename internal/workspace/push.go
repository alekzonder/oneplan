package workspace

import (
	"fmt"
	"github.com/alekzonder/oneplan/internal/planning"
	"github.com/alekzonder/oneplan/pkg/module"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

func (w *Workspace) preflight(k string) error {
	e := w.Entries[k]
	if e == nil || w.Records[k].Task == nil {
		return fmt.Errorf("missing base or snapshot; run pull")
	}
	if len(e.Conflicts) > 0 {
		return fmt.Errorf("resolve conflicts first")
	}
	for f, m := range w.Fields {
		if m == "pull" && !equal(w.Docs[k].Task[f], e.Base[f]) {
			return fmt.Errorf("read-only field %s", f)
		}
	}
	return nil
}
func (w *Workspace) checkRefs(t Task) error {
	refs := slices.Clone(list(t["depends_on"]))
	if p := text(t["parent"]); p != "" {
		refs = append(refs, p)
	}
	for _, k := range refs {
		if strings.HasSuffix(k, ".md") {
			return fmt.Errorf("unpublished reference %s", k)
		}
		if e := w.Entries[k]; e != nil && len(e.Conflicts) > 0 {
			return fmt.Errorf("conflicting reference %s", k)
		}
		if msg := w.Missing[k]; msg != "" {
			return fmt.Errorf("unavailable reference %s", k)
		}
	}
	return nil
}
func (w *Workspace) send(c Caller, k string, changes Task) error {
	if len(changes) == 0 {
		return nil
	}
	d, e := w.Docs[k], w.Entries[k]
	r, err := get(c, k)
	if err != nil {
		return err
	}
	if !equal(r.Task, w.Records[k].Task) || r.Version != w.Records[k].Version || !maps.Equal(r.Links, w.Records[k].Links) {
		return fmt.Errorf("remote changed; run pull")
	}
	req := module.Request{Task: w.normalized(d), Changes: changes, Version: r.Version, Links: r.Links}
	if _, err = c.Call("validate", req); err != nil {
		return err
	}
	if _, err = c.Call("push", req); err != nil {
		return err
	}
	after, err := get(c, k)
	if err != nil {
		return err
	}
	after.Selected = w.Records[k].Selected
	for field, mode := range w.Fields {
		if _, changed := changes[field]; !changed && mode == "bidirectional" && !equal(r.Task[field], after.Task[field]) {
			return fmt.Errorf("concurrent change to %s; pull before retrying", field)
		}
	}
	for f, v := range changes {
		if f == "depends_on" && slices.Equal(sorted(list(v)), sorted(list(after.Task[f]))) {
			continue
		}
		if w.Fields[f] != "push" && !equal(after.Task[f], v) {
			return fmt.Errorf("unconfirmed %s; pull before retrying", f)
		}
	}
	for f, v := range changes {
		e.Base[f] = v
	}
	w.Records[k] = after
	w.remember(d, e)
	if err = w.persist(); err != nil {
		return err
	}
	w.Log = append(w.Log, fmt.Sprintf("sent %s %v", k, keys(changes)))
	return w.cache()
}
func (w *Workspace) batch(only string) (map[string]Task, bool) {
	jobs := map[string]Task{}
	graph := map[string]Task{}
	for k, r := range w.Records {
		graph[k] = maps.Clone(r.Task)
	}
	safe := true
	for _, k := range keys(w.Docs) {
		if (only != "" && only != k) || text(w.Docs[k].Task["key"]) == "" {
			continue
		}
		changes := w.changes(k)
		if err := w.preflight(k); err != nil {
			w.problem(k, err)
			if changes["depends_on"] != nil {
				safe = false
			}
			continue
		}
		if len(changes) == 0 {
			continue
		}
		t := w.normalized(w.Docs[k])
		if err := w.checkRefs(t); err != nil {
			w.problem(k, err)
			safe = false
			continue
		}
		if changes["parent"] != nil {
			changes["parent"] = t["parent"]
			// Retain the old parent until all intermediate edges have been checked.
			graph[k]["depends_on"] = edges(nil, []string{text(t["parent"])}, list(graph[k]["depends_on"]))
		}
		if changes["depends_on"] != nil {
			changes["depends_on"] = t["depends_on"]
			graph[k]["depends_on"] = edges(nil, list(t["depends_on"]), list(graph[k]["depends_on"]))
		}
		jobs[k] = changes
	}
	for _, cycle := range planning.Cycles(graph) {
		for _, k := range cycle {
			if jobs[k] != nil {
				w.problem(k, fmt.Errorf("intermediate cycle %v", cycle))
				delete(jobs, k)
				safe = false
			}
		}
	}
	return jobs, safe
}
func (w *Workspace) Push(c Caller, only string) error {
	jobs, safe := w.batch(only)
	removals := map[string]Task{}
	for _, k := range keys(jobs) {
		changes := jobs[k]
		deps := changes["depends_on"]
		delete(changes, "depends_on")
		if err := w.send(c, k, changes); err != nil {
			w.problem(k, err)
			safe = false
			continue
		}
		if deps == nil {
			continue
		}
		current := list(w.Records[k].Task["depends_on"])
		union := edges(nil, current, list(deps))
		if !slices.Equal(union, sorted(current)) {
			if err := w.send(c, k, Task{"depends_on": union}); err != nil {
				w.problem(k, err)
				safe = false
				continue
			}
		}
		if !slices.Equal(union, sorted(list(deps))) {
			removals[k] = Task{"depends_on": deps}
		}
	}
	for _, k := range keys(removals) {
		if !safe {
			w.problem(k, fmt.Errorf("retained old links after preflight or write failure"))
			continue
		}
		if err := w.send(c, k, removals[k]); err != nil {
			w.problem(k, err)
		}
	}
	return nil
}
func (w *Workspace) Publish(c Caller, path string) error {
	d := w.Docs[path]
	if d == nil || text(d.Task["key"]) != "" {
		return fmt.Errorf("expected a local draft path")
	}
	if len(w.Pending) > 0 {
		return fmt.Errorf("creation already attempted; verify the remote key before recovery")
	}
	t := w.normalized(d)
	if err := w.checkRefs(t); err != nil {
		return err
	}
	req := module.Request{Task: t, Changes: w.changes(path), Create: true}
	delete(req.Changes, "depends_on")
	if t["parent"] != nil {
		req.Changes["parent"] = t["parent"]
	}
	if _, err := c.Call("validate", req); err != nil {
		return err
	}
	w.Pending[path] = ""
	if err := w.persist(); err != nil {
		return err
	}
	res, err := c.Call("push", req)
	if err != nil {
		return err
	}
	if res.Key == "" {
		return fmt.Errorf("unconfirmed creation")
	}
	w.Pending[path] = res.Key
	if err = w.persist(); err != nil {
		return err
	}
	return w.bind(c, path, res.Key, req.Changes)
}
func (w *Workspace) NotCreated(path string) error {
	key, pending := w.Pending[path]
	if !pending || key != "" || w.Docs[path] == nil || text(w.Docs[path].Task["key"]) != "" {
		return fmt.Errorf("expected a pending draft without a confirmed key")
	}
	delete(w.Pending, path)
	return w.persist()
}

func (w *Workspace) bind(c Caller, path, k string, created Task) error {
	d := w.Docs[path]
	if linked := w.Docs[k]; linked != nil {
		if linked.Path != path {
			return fmt.Errorf("key already linked to %s", linked.Path)
		}
		d = linked
	}
	key, ok := w.Pending[path]
	if !ok || d == nil || k == "" || (key != "" && key != k) {
		return fmt.Errorf("invalid recovery for %s", path)
	}
	r, err := get(c, k)
	if err != nil {
		return err
	}
	if created == nil && text(d.Task["title"]) != text(r.Task["title"]) {
		return fmt.Errorf("verify title before linking")
	}
	d.Task["key"] = k
	if err = w.save(d); err != nil {
		return err
	}
	delete(w.Docs, path)
	w.Docs[k] = d
	w.Entries[k] = &Entry{Path: path, Base: maps.Clone(created)}
	if created == nil {
		w.Entries[k].Base = Task{}
	}
	if w.Records == nil {
		w.Records = map[string]Record{}
	}
	w.Records[k] = r
	if err = w.importOne(k, r); err != nil {
		return err
	}
	for _, doc := range w.Docs {
		norm := w.normalized(doc)
		if !equal(norm["parent"], doc.Task["parent"]) || !equal(norm["depends_on"], doc.Task["depends_on"]) {
			replaceRef(doc, path, k)
			if err = w.save(doc); err != nil {
				return err
			}
		}
	}
	delete(w.Pending, path)
	w.Log = append(w.Log, "published "+k)
	if err = w.persist(); err != nil {
		return err
	}
	if err = w.cache(); err != nil {
		return err
	}
	if created == nil {
		return nil
	}
	return w.Push(c, k)
}
func replaceRef(d *Document, path, k string) {
	match := func(ref string) bool { return filepath.Join(filepath.Dir(d.Path), ref) == path }
	if match(text(d.Task["parent"])) {
		d.Task["parent"] = k
	}
	if d.Task["depends_on"] != nil {
		refs := list(d.Task["depends_on"])
		for i, r := range refs {
			if match(r) {
				refs[i] = k
			}
		}
		d.Task["depends_on"] = refs
	}
}
