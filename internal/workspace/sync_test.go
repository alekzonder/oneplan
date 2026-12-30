package workspace

import (
	"fmt"
	"github.com/alekzonder/oneplan/pkg/module"
	"maps"
	"os"
	"testing"
)

type fake struct {
	records          map[string]Record
	writes           int
	timeout, partial bool
}

func (f *fake) Call(op string, r module.Request) (module.Response, error) {
	if op == "push" {
		f.writes++
		if f.timeout {
			return module.Response{}, fmt.Errorf("timeout")
		}
		k := text(r.Task["key"])
		if r.Create {
			k = "NEW-1"
			f.records[k] = Record{Task: Task{"key": k}, Version: "1"}
		}
		t := maps.Clone(f.records[k].Task)
		maps.Copy(t, r.Changes)
		f.records[k] = Record{Task: t, Version: "2", Selected: true}
		return module.Response{Key: k}, nil
	}
	return module.Response{Records: maps.Clone(f.records), Partial: f.partial}, nil
}
func setup(t *testing.T) (*Workspace, *fake) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	w, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Close)
	w.Fields = map[string]string{"title": "bidirectional", "description": "bidirectional", "status": "pull", "planning_status": "local", "depends_on": "bidirectional", "importance": "bidirectional"}
	f := &fake{records: map[string]Record{}}
	for _, k := range []string{"A", "B", "C"} {
		f.records[k] = Record{Task: Task{"key": k, "title": k, "description": "body", "status": "open", "depends_on": []string{}}, Version: "1", Selected: true}
	}
	return w, f
}
func TestSync(t *testing.T) {
	w, f := setup(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(w.Pull(f))
	w.Docs["A"].Task["title"] = "mine"
	w.Docs["B"].Task["importance"] = 91
	f.records["A"].Task["title"] = "theirs"
	must(w.Pull(f))
	must(w.Push(f, ""))
	if f.writes != 1 || f.records["B"].Task["importance"] != 91 || w.Docs["A"].Task["title"] != "mine" {
		t.Fatal(w.Problems, f.writes)
	}
	must(w.Resolve(f, "A", "title", "local"))
	must(w.Push(f, ""))
	must(w.Push(f, ""))
	if f.writes != 2 || f.records["A"].Task["title"] != "mine" {
		t.Fatal(f.writes, w.Problems)
	}
	f.partial = true
	if w.Pull(f) == nil {
		t.Fatal("incomplete pull")
	}
	if !equal(edges([]string{"B"}, []string{}, []string{"B", "C"}), []string{"C"}) {
		t.Fatal("lost external edge")
	}
}
func TestRestore(t *testing.T) {
	w, f := setup(t)
	for _, op := range []func() error{func() error { return w.Pull(f) }, func() error {
		d := w.Docs["B"]
		d.Task["planning_status"] = "ready"
		return w.save(d)
	}, func() error { return os.Rename(".oneplan/tasks/B.md", ".oneplan/tasks/new.md") }} {
		if err := op(); err != nil {
			t.Fatal(err)
		}
	}
	w.Close()
	w, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if err = w.Pull(f); err != nil || w.Entries["B"].Path != "tasks/new.md" {
		t.Fatal(err)
	}
	if err = os.Remove(".oneplan/tasks/new.md"); err != nil {
		t.Fatal(err)
	}
	delete(w.Docs, "B")
	if err = w.Pull(f); err != nil || w.Docs["B"].Task["planning_status"] != "ready" {
		t.Fatal(err)
	}
}
func TestUncertain(t *testing.T) {
	w, f := setup(t)
	f.timeout = true
	k := "tasks/demo.md"
	w.Docs[k] = &Document{Path: k, Task: Task{"title": "hello"}}
	if w.Publish(f, k) == nil {
		t.Fatal("expected timeout")
	}
	if w.Publish(f, k) == nil || f.writes != 1 {
		t.Fatal(f.writes)
	}
}
func TestMissingBase(t *testing.T) {
	w, f := setup(t)
	if err := w.Pull(f); err != nil {
		t.Fatal(err)
	}
	delete(w.Entries, "A")
	w.Docs["A"].Task["importance"] = 97
	for range 2 {
		if err := w.Pull(f); err != nil {
			t.Fatal(err)
		}
	}
	if len(w.Entries["A"].Conflicts) == 0 {
		t.Fatal("lost conflict on second pull")
	}
}

type concurrent struct{ *fake }

func (c concurrent) Call(op string, r module.Request) (module.Response, error) {
	res, err := c.fake.Call(op, r)
	if op == "push" && r.Changes["title"] != nil {
		c.records["A"].Task["depends_on"] = []string{"C"}
	}
	return res, err
}
func TestConcurrentLinks(t *testing.T) {
	w, f := setup(t)
	if err := w.Pull(f); err != nil {
		t.Fatal(err)
	}
	w.Docs["A"].Task["title"] = "changed"
	w.Docs["A"].Task["depends_on"] = []string{"B"}
	if err := w.Push(concurrent{f}, ""); err != nil {
		t.Fatal(err)
	}
	if f.writes != 1 || len(w.Problems) == 0 {
		t.Fatal("failed to stop after concurrent change")
	}
	if err := w.Pull(f); err != nil {
		t.Fatal(err)
	}
	if !equal(w.Docs["A"].Task["depends_on"], []string{"B", "C"}) {
		t.Fatal(w.Docs["A"].Task)
	}
}

func TestDependencyWithoutCache(t *testing.T) {
	w, f := setup(t)
	f.records["A"].Task["depends_on"] = []string{"B"}
	if err := w.Pull(f); err != nil {
		t.Fatal(err)
	}
	delete(w.Docs["A"].Task, "depends_on")
	w.Records = nil
	if err := w.Dep("add", "A", "C"); err != nil {
		t.Fatal(err)
	}
	if !equal(w.Docs["A"].Task["depends_on"], []string{"B", "C"}) {
		t.Fatal(w.Docs["A"].Task)
	}
	delete(w.Docs["A"].Task, "depends_on")
	delete(w.Entries, "A")
	if w.Dep("add", "A", "C") == nil {
		t.Fatal("guessed blockers")
	}
}

func TestIntermediateParentCycle(t *testing.T) {
	w, f := setup(t)
	w.Fields["parent"] = "bidirectional"
	f.records["B"].Task["parent"] = "A"
	if err := w.Pull(f); err != nil {
		t.Fatal(err)
	}
	w.Docs["A"].Task["parent"] = "B"
	w.Docs["B"].Task["parent"] = "C"
	if err := w.Push(f, ""); err != nil || f.writes != 0 || len(w.Problems) == 0 {
		t.Fatal(err, f.writes, w.Problems)
	}
}

func TestClearOptionalFields(t *testing.T) {
	w, f := setup(t)
	w.Fields["parent"] = "bidirectional"
	f.records["A"].Task["parent"] = "B"
	f.records["A"].Task["importance"] = 91
	if err := w.Pull(f); err != nil {
		t.Fatal(err)
	}
	d := w.Docs["A"]
	delete(d.Task, "parent")
	delete(d.Task, "importance")
	if len(w.changes("A")) != 0 {
		t.Fatal("omission requested changes")
	}
	if err := w.Pull(f); err != nil || d.Task["parent"] != "B" || d.Task["importance"] != 91 {
		t.Fatal(err, d.Task)
	}
	d.Task["importance"] = nil
	if err := w.Edit("update", "A", Task{"parent": ""}); err != nil {
		t.Fatal(err)
	}
	if err := w.Pull(f); err != nil {
		t.Fatal(err)
	}
	if err := w.Push(f, ""); err != nil || len(w.Problems) != 0 || f.records["A"].Task["parent"] != nil || f.records["A"].Task["importance"] != nil {
		t.Fatal(err, w.Problems, f.records["A"])
	}
}

func TestRecovery(t *testing.T) {
	w, f := setup(t)
	path := "tasks/demo.md"
	if err := w.Edit("create", "Demo", Task{}); err != nil {
		t.Fatal(err)
	}
	f.timeout = true
	if err := w.scan(); err != nil {
		t.Fatal(err)
	}
	if w.Publish(f, path) == nil {
		t.Fatal("expected timeout")
	}
	if err := w.NotCreated(path); err != nil || len(w.Pending) != 0 {
		t.Fatal(err, w.Pending)
	}
	w.Pending[path] = "NEW-1"
	if w.NotCreated(path) == nil {
		t.Fatal("forgot known key")
	}
	d := w.Docs[path]
	d.Task["key"] = "NEW-1"
	d.Task["importance"] = 90
	delete(w.Docs, path)
	w.Docs["NEW-1"] = d
	f.records["NEW-1"] = Record{Task: Task{"key": "NEW-1", "title": "Demo"}}
	if err := w.bind(f, path, "NEW-1", nil); err != nil || f.writes != 1 || len(w.Pending) != 0 {
		t.Fatal(err, f.writes, w.Pending)
	}
}
