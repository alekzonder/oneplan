package workspace

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alekzonder/oneplan/internal/planning"
	"github.com/spf13/cobra"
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
	if err := w.Edit("update", "C", Task{"parent": "A", "importance": 2}); err == nil || !strings.Contains(err.Error(), "parent") {
		t.Fatal(err)
	}
	w.Close()
	w = openStorage(t)
	mustSync(t, w.Edit("update", "C", Task{"parent": "A"}))
	mustSync(t, w.Push(f, ""))
	if f.records["C"].Task["parent"] != "A" || f.records["B"].Task["importance"] != 7 || f.records["C"].Task["importance"] != 3 {
		t.Fatal(f, w.Problems)
	}
	mustSync(t, w.Pull(f))
	mustSync(t, w.Move("C", "last", ""))
	mustSync(t, w.Push(f, ""))
	if len(w.Problems) > 0 {
		t.Fatal(w.Problems)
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

func TestUnsafeSelectionAndScoreCorrection(t *testing.T) {
	w, f := setup(t)
	w.Order.Descending = true
	for k, n := range map[string]int{"A": 90, "B": 90, "C": 85} {
		f.records[k].Task["importance"] = n
	}
	f.records["D"] = Record{Task: Task{"key": "D", "type": "project", "title": "D", "importance": 70}, Selected: true, Version: "1"}
	mustSync(t, w.Pull(f))
	warnings := w.orderDiagnostics()
	if len(warnings) != 1 || warnings[0].Pending || warnings[0].Kind != "duplicate" || len(warnings[0].Keys) != 2 || !strings.Contains(warnings[0].Message, "Duplicate importance 90") {
		t.Fatal(warnings)
	}
	w.Docs["A"].Task["description"] = "allowed"
	mustSync(t, w.Execute(f, prepare(t, w, f, "A")))
	mustSync(t, w.Move("C", "first", ""))
	mustSync(t, w.Pull(f))
	w.Docs["D"].Task["title"] = "independent"
	w.Docs["A"].Task["description"] = "later"
	b := prepare(t, w, f, "C", "D")
	if w.Execute(f, b) == nil || f.writes != 1 {
		t.Fatal("sent despite invalid reorder", b, f.writes)
	}
	checkOrderPreview(t, w, f, b)
	mustSync(t, w.Execute(f, prepare(t, w, f, "D")))
	if f.writes != 2 || rank(w.Docs["C"]) != 1 || w.changes("A")["description"] != "later" {
		t.Fatal(f.writes, w.Docs["C"], w.changes("A"))
	}
	f.records["B"].Task["importance"] = 88
	mustSync(t, w.Pull(f))
	b = prepare(t, w, nil, "C")
	if len(b.Problems) > 0 || !b.Added["A"] || !b.Added["B"] || len(b.Jobs["A"]) != 1 || b.Jobs["C"]["importance"] != 90 || b.Jobs["A"]["importance"] != 88 || b.Jobs["B"]["importance"] != 85 {
		t.Fatal(b, w.Problems)
	}
}

func TestInvalidScoreDetails(t *testing.T) {
	w, f := setup(t)
	w.Order.Min, w.Order.Max = -5, 42
	f.records["B"].Task["importance"] = "oops"
	f.records["C"].Task["importance"] = 43
	mustSync(t, w.Pull(f))
	issues := w.orderDiagnostics()
	if len(issues) != 3 {
		t.Fatal(issues)
	}
	for i, kind := range []string{"missing", "malformed", "out_of_range"} {
		d := issues[i]
		if d.Kind != kind || len(d.Keys) != 1 || d.Keys[0] != []string{"A", "B", "C"}[i] || !strings.Contains(d.Message, []string{"(unset)", "oops", "-5..42"}[i]) {
			t.Fatal(d)
		}
	}
}

func TestRemoteTieDuringPendingMove(t *testing.T) {
	w, f := sparse(t)
	mustSync(t, w.Pull(f))
	mustSync(t, w.Move("A", "first", ""))
	f.records["B"].Task["importance"] = 3
	mustSync(t, w.Pull(f))
	b := prepare(t, w, f, "A")
	if len(b.OrderDiagnostics) != 1 || b.OrderDiagnostics[0].Kind != "duplicate" || w.Execute(f, b) == nil || f.writes != 0 {
		t.Fatal(b)
	}
}

func checkOrderPreview(t *testing.T, w *Workspace, f *fake, b Batch) {
	t.Helper()
	var out bytes.Buffer
	cmd := &cobra.Command{Use: "sync"}
	cmd.SetOut(&out)
	if w.submit(cmd, f, b, nil, true, false, true) == nil || f.writes != 1 {
		t.Fatal(out.String())
	}
	var result struct {
		Diagnostics []planning.OrderDiagnostic `json:"order_diagnostics"`
		Sent        bool
	}
	mustSync(t, json.Unmarshal(out.Bytes(), &result))
	if result.Sent || len(result.Diagnostics) != 1 {
		t.Fatal(result)
	}
	d := result.Diagnostics[0]
	if !d.Pending || d.Group != "tasks" || len(d.Local) != 3 || d.Local[0].Key != "C" || d.Local[0].Position != 1 || d.Local[0].Value != float64(85) {
		t.Fatal(d)
	}
	out.Reset()
	w.printBatch(&out, b, w.reportFor(true, &b))
	if strings.Contains(out.String(), "No changes to published tasks") || strings.Count(out.String(), "Duplicate importance 90") != 1 || !strings.Contains(out.String(), "No changes sent") {
		t.Fatal(out.String())
	}
}
