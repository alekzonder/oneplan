package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

func sparse(t *testing.T) (*Workspace, *fake) {
	t.Helper()
	w, f := setup(t)
	for k, n := range map[string]int{"C": 3, "B": 7, "A": 15} {
		f.records[k].Task["importance"] = n
	}
	return w, f
}
func TestSparseOrder(t *testing.T) {
	w, f := sparse(t)
	b := f.records["B"]
	b.Selected = false
	f.records["B"] = b
	mustSync(t, w.Pull(f))
	mustSync(t, w.Push(f, ""))
	if rank(w.Docs["C"]) != 1 || rank(w.Docs["A"]) != 2 || f.writes != 0 {
		t.Fatal(w.Docs, w.Problems)
	}
	mustSync(t, w.Move("A", "first", ""))
	if w.changes("A")["importance"] != 3 || w.changes("C")["importance"] != 15 {
		t.Fatal(w.changes("A"), w.changes("C"))
	}
	w.Close()
	mustSync(t, os.Remove(".oneplan/cache/snapshot.json"))
	w, err := Open()
	mustSync(t, err)
	defer w.Close()
	for range 2 {
		mustSync(t, w.Pull(f))
		mustSync(t, w.Push(f, ""))
	}
	if f.writes != 2 || len(w.Problems) != 0 || f.records["A"].Task["importance"] != 3 || f.records["B"].Task["importance"] != 7 || f.records["C"].Task["importance"] != 15 {
		t.Fatal(w.Problems, f)
	}
}
func TestOrderConflict(t *testing.T) {
	w, f := sparse(t)
	mustSync(t, w.Pull(f))
	w.Docs["A"].Task["importance"] = 1
	f.records["C"].Task["importance"] = 20
	mustSync(t, w.Pull(f))
	mustSync(t, w.Push(f, ""))
	if f.writes != 0 || rank(w.Docs["A"]) != 1 || w.Entries["C"].Conflicts["importance"] != 20 {
		t.Fatal(w.Problems, f)
	}
	mustSync(t, w.Resolve(f, "A", "importance", "remote"))
	mustSync(t, w.Push(f, ""))
	if rank(w.Docs["B"]) != 1 || rank(w.Docs["C"]) != 3 || f.writes != 0 {
		t.Fatal(w.Problems, f)
	}
}
func TestCloneOrder(t *testing.T) {
	w, f := sparse(t)
	mustSync(t, w.Pull(f))
	clear(w.Entries)
	mustSync(t, w.Pull(f))
	if len(w.Problems) != 0 {
		t.Fatal(w.Problems)
	}
	clear(w.Entries)
	f.records["A"].Task["importance"] = 1
	for range 2 {
		mustSync(t, w.Pull(f))
	}
	if rank(w.Docs["A"]) != 3 || w.Entries["A"].Conflicts["importance"] != 1 {
		t.Fatal(w.Problems)
	}
	mustSync(t, w.Resolve(f, "C", "importance", "local"))
	mustSync(t, w.Push(f, ""))
	if f.records["A"].Task["importance"] != 7 || f.writes != 3 {
		t.Fatal(f, w.Problems)
	}
}
func TestUnsafeOrder(t *testing.T) {
	w, f := sparse(t)
	mustSync(t, w.Pull(f))
	mustSync(t, w.Move("A", "first", ""))
	f.records["B"].Task["importance"] = 8
	mustSync(t, w.Push(f, ""))
	if f.writes != 0 || len(w.Problems) == 0 {
		t.Fatal(f)
	}
	w.Order = nil
	mustSync(t, w.Move("A", "first", ""))
	mustSync(t, w.Push(f, ""))
	if f.writes != 0 || rank(w.Docs["A"]) != 1 || w.Entries["A"].OrderIssue == "" {
		t.Fatal(f, w.Problems)
	}
}
func TestPublishByID(t *testing.T) {
	w, f := sparse(t)
	mustSync(t, w.Pull(f))
	w.Fields["parent"] = "bidirectional"
	id := w.Docs["A"].Task["id"]
	mustSync(t, w.Edit("create", "Demo", Task{"parent": id}))
	draft := w.created
	mustSync(t, w.transition("expand", draft, false))
	notes := filepath.Join(filepath.Dir(w.Docs[draft].Path), "docs", "notes.md")
	mustSync(t, os.MkdirAll(filepath.Dir(notes), 0700))
	mustSync(t, os.WriteFile(notes, []byte("notes"), 0600))
	mustSync(t, w.Publish(f, draft))
	if _, err := os.Stat(notes); err != nil || !w.expanded["NEW-1"] {
		t.Fatal(err, w.expanded)
	}
	if w.ID(draft) != "NEW-1" || w.Publish(f, draft) == nil || f.records["NEW-1"].Task["parent"] != "A" || f.records["NEW-1"].Task["importance"] != nil {
		t.Fatal(w.Problems, f)
	}
}
func TestStopFailedOrder(t *testing.T) {
	w, f := sparse(t)
	w.Order.Descending = true
	mustSync(t, w.Pull(f))
	if rank(w.Docs["A"]) != 1 {
		t.Fatal(w.Docs["A"])
	}
	mustSync(t, w.Move("A", "last", ""))
	f.timeout = true
	mustSync(t, w.Push(f, ""))
	if f.writes != 1 || w.changes("C")["importance"] != 7 {
		t.Fatal(f, w.Problems)
	}
}
func TestMissingOrderValue(t *testing.T) {
	w, f := sparse(t)
	delete(f.records["A"].Task, "importance")
	mustSync(t, w.Pull(f))
	mustSync(t, w.Move("A", "last", ""))
	mustSync(t, w.Push(f, ""))
	if f.writes != 0 || w.Entries["A"].OrderIssue == "" || rank(w.Docs["A"]) != 3 {
		t.Fatal(f, w.Problems)
	}
}
func TestArchiveDuringPendingOrder(t *testing.T) {
	w, f := sparse(t)
	mustSync(t, w.Pull(f))
	mustSync(t, w.Move("A", "first", ""))
	b := f.records["B"]
	b.State = "closed"
	b.Task["status"] = "done"
	f.records["B"] = b
	mustSync(t, w.Pull(f))
	mustSync(t, w.Push(f, ""))
	if f.writes != 0 || w.Entries["A"].Conflicts["importance"] == nil {
		t.Fatal(w.Problems, f)
	}
	mustSync(t, w.Resolve(f, "A", "importance", "remote"))
	mustSync(t, w.Push(f, ""))
	if f.writes != 0 || rank(w.Docs["C"]) != 1 {
		t.Fatal(w.Problems, f)
	}
}

func TestMoveBetweenRemoteGroups(t *testing.T) {
	w, f := sparse(t)
	w.Fields["parent"] = "bidirectional"
	f.records["B"].Task["parent"] = "A"
	mustSync(t, w.Pull(f))
	mustSync(t, w.Edit("update", "C", Task{"parent": "A", "importance": 2}))
	mustSync(t, w.Push(f, ""))
	if f.records["B"].Task["importance"] != 7 || f.records["C"].Task["importance"] != 3 || w.Entries["B"].OrderIssue == "" {
		t.Fatal(f, w.Problems)
	}
}

func TestCloneParentConflict(t *testing.T) {
	w, f := sparse(t)
	w.Fields["parent"] = "bidirectional"
	mustSync(t, w.Pull(f))
	clear(w.Entries)
	f.records["B"].Task["parent"] = "A"
	for range 2 {
		mustSync(t, w.Pull(f))
		if w.Entries["B"].Conflicts["parent"] != "A" || w.Docs["B"].Task["parent"] != nil {
			t.Fatal(w.Entries["B"], w.Docs["B"])
		}
	}
	mustSync(t, w.Resolve(f, "B", "parent", "local"))
	mustSync(t, w.Push(f, ""))
	if f.records["B"].Task["parent"] != nil {
		t.Fatal(f, w.Problems)
	}
}

func TestRemoteReopenAppends(t *testing.T) {
	w, f := sparse(t)
	for _, state := range []string{"open", "closed", "open", "open"} {
		r := f.records["C"]
		r.State = state
		r.Task["status"] = state
		f.records["C"] = r
		mustSync(t, w.Pull(f))
	}
	mustSync(t, w.Push(f, ""))
	if rank(w.Docs["C"]) != 3 || f.writes != 0 {
		t.Fatal(w.Docs["C"], f)
	}
}
