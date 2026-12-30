package workspace

import (
	"fmt"

	"maps"
	"slices"
	"strconv"

	"github.com/alekzonder/oneplan/pkg/module"
)

func (w *Workspace) preflight(k string) error {
	e := w.Entries[k]
	if e == nil || w.Records[k].Task == nil {
		return fmt.Errorf("missing base or snapshot; run pull")
	}

	t := w.normalized(w.Docs[k])
	for f, m := range w.Fields {
		if !localField(f) && m == "pull" && !equal(t[f], e.Base[f]) {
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
		if w.Records[k].Task == nil || w.Docs[k] != nil && w.Docs[k].Task["key"] == nil {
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
func (w *Workspace) outgoing(d *Document) Task {
	t := w.normalized(d)
	for f := range t {
		if localField(f) || w.Fields[f] == "local" || f == "status" || f == "priority" || (w.Fields[f] == "" && f != "key" && f != "queue") {
			delete(t, f)
		}
	}
	return t
}
func (w *Workspace) request(k string, changes Task) module.Request {
	r := w.Records[k]
	d := w.Docs[k]
	if len(changes) == 1 && changes["importance"] != nil {
		d = &Document{Task: r.Task}
	}
	return module.Request{Task: w.outgoing(d), Before: r.Task, Changes: changes, Version: r.Version, Links: r.Links}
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
		return ErrDrift
	}
	req := w.request(k, changes)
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
	after.Descendant = w.Records[k].Descendant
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
		if f == "importance" {
			if e.Target == nil {
				// A neighbor can move temporarily even when its final position was unchanged.
				slot, _ := strconv.Atoi(text(e.Base[f]))
				e.Target = &slot
			} else if equal(*e.Target, v) {
				e.Target = nil
			}
		}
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
func (w *Workspace) Push(c Caller, only string) error {
	var args []string
	if only != "" {
		args = []string{only}
	}
	s, err := w.Scope(args, "", false)
	if err != nil {
		return err
	}
	b := w.Prepare(c, s)
	if err = w.Execute(c, b); err != nil {
		w.problem("push", err)
	}
	return nil
}
func (w *Workspace) Publish(c Caller, id string) error {
	d := w.Docs[id]
	if d == nil || text(d.Task["key"]) != "" {
		return fmt.Errorf("expected a local draft id")
	}
	if len(w.Pending) > 0 {
		return fmt.Errorf("creation already attempted; verify the remote key before recovery")
	}
	t := w.normalized(d)
	if err := w.checkRefs(t); err != nil {
		return err
	}
	req := module.Request{Task: w.outgoing(d), Changes: w.changes(id), Create: true}
	delete(req.Changes, "depends_on")
	if t["parent"] != nil {
		req.Changes["parent"] = t["parent"]
	}
	if _, err := c.Call("validate", req); err != nil {
		return err
	}
	w.Pending[id] = ""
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
	w.Pending[id] = res.Key
	if err = w.persist(); err != nil {
		return err
	}
	return w.bind(c, id, res.Key, req.Changes)
}
func (w *Workspace) NotCreated(id string) error {
	key, pending := w.Pending[id]
	if !pending || key != "" || w.Docs[id] == nil || text(w.Docs[id].Task["key"]) != "" {
		return fmt.Errorf("expected a pending draft without a confirmed key")
	}
	delete(w.Pending, id)
	return w.persist()
}

func (w *Workspace) bind(c Caller, id, k string, created Task) error {
	d := w.Docs[id]
	if linked := w.Docs[k]; linked != nil {
		if text(linked.Task["id"]) != id {
			return fmt.Errorf("key already linked to %s", linked.Path)
		}
		d = linked
	}
	key, ok := w.Pending[id]
	if !ok || d == nil || k == "" || (key != "" && key != k) {
		return fmt.Errorf("invalid recovery for %s", id)
	}
	r, err := get(c, k)
	if err != nil {
		return err
	}
	if created == nil && text(d.Task["title"]) != text(r.Task["title"]) {
		return fmt.Errorf("verify title before linking")
	}
	d.Task["key"] = k
	delete(d.Task, "status")
	delete(d.Task, "completed_at")
	delete(w.Docs, id)
	w.Docs[k] = d
	w.expanded[k] = w.expanded[k] || w.expanded[id]
	delete(w.expanded, id)
	w.Entries[k] = &Entry{Path: d.Path, Base: maps.Clone(created)}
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
	set(w.Entries[k].Base, "importance", r.Task["importance"])
	w.Entries[k].Visible = r.Selected || r.Descendant
	delete(w.Pending, id)
	w.Log = append(w.Log, "published "+k)
	if err = w.Organize(false); err != nil {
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
