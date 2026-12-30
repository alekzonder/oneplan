package workspace

import (
	"errors"
	"github.com/alekzonder/oneplan/pkg/module"
	"slices"
	"strings"
	"testing"
)

func TestScope(t *testing.T) {
	w, f := setup(t)
	w.Fields["parent"] = "bidirectional"
	f.records["B"].Task["parent"] = "A"
	mustSync(t, w.Pull(f))
	w.Docs["B"].Task["parent"] = nil
	w.Docs["C"].Task["parent"] = "B"
	id := text(w.Docs["A"].Task["id"])
	for _, tc := range []struct {
		args []string
		tree string
		want []string
	}{
		{[]string{id, "A", "C"}, "", []string{"A", "C"}},
		{nil, id, []string{"A", "B"}},
		{nil, "B", []string{"B", "C"}},
	} {
		s, err := w.Scope(tc.args, tc.tree, false)
		mustSync(t, err)
		if !slices.Equal(keys(s.Selected), tc.want) {
			t.Fatal(s)
		}
	}
	if _, err := w.Scope([]string{"C"}, "B", false); err == nil {
		t.Fatal("mixed scope")
	}
	r := w.Records["A"]
	r.Children = []string{"lost"}
	w.Records["A"] = r
	w.Missing = map[string]string{"lost": "403"}
	if _, err := w.Scope(nil, "A", false); err == nil {
		t.Fatal("incomplete tree")
	}
	s, err := w.Scope(nil, "A", true)
	mustSync(t, err)
	if s.Skipped["lost"] == "" || len(s.Selected) != 2 {
		t.Fatal(s)
	}
}

type transferCaller struct {
	*fake
	sent []string
}

func (f *transferCaller) Call(op string, r module.Request) (module.Response, error) {
	if op == "push" {
		f.sent = append(f.sent, text(r.Task["key"]))
	}
	return f.fake.Call(op, r)
}
func prepare(t *testing.T, w *Workspace, c Caller, args ...string) Batch {
	t.Helper()
	s, err := w.Scope(args, "", false)
	mustSync(t, err)
	return w.Prepare(c, s)
}
func TestScopedTransfer(t *testing.T) {
	w, f := setup(t)
	c := &transferCaller{fake: f}
	f.records["A"].Task["depends_on"] = []string{"B"}
	mustSync(t, w.Pull(c))
	w.Docs["A"].Task["depends_on"] = []string{}
	w.Docs["C"].Task["depends_on"] = []string{"B"}
	w.Docs["B"].Task["title"] = "later"
	b := prepare(t, w, c, "A")
	if len(b.Problems) == 0 || w.Execute(c, b) == nil || f.writes != 0 {
		t.Fatal(b)
	}
	b = prepare(t, w, c, "A", "C")
	f.timeout = true
	if w.Execute(c, b) == nil || !slices.Equal(c.sent, []string{"C"}) {
		t.Fatal(c.sent)
	}
	f.timeout = false
	mustSync(t, w.Execute(c, b))
	if !slices.Equal(c.sent, []string{"C", "C", "A"}) || w.changes("B")["title"] != "later" {
		t.Fatal(c.sent)
	}
}
func TestScopedDrift(t *testing.T) {
	w, f := setup(t)
	mustSync(t, w.Pull(f))
	w.Docs["A"].Task["title"] = "now"
	w.Docs["C"].Task["title"] = "also"
	b := prepare(t, w, f)
	r := f.records["C"]
	r.Version = "changed"
	f.records["C"] = r
	if !errors.Is(w.Execute(f, b), ErrDrift) || f.writes != 0 {
		t.Fatal(f.writes)
	}
}
func TestScopedOrder(t *testing.T) {
	w, f := sparse(t)
	w.Order.Descending = true
	f.records["D"] = Record{Task: Task{"key": "D", "title": "D", "importance": 1}, Selected: true, Version: "1"}
	mustSync(t, w.Pull(f))
	mustSync(t, w.Move("B", "first", ""))
	mustSync(t, w.Move("D", "before", "C"))
	w.Docs["A"].Task["title"] = "later"
	b := prepare(t, w, f, "B")
	if !b.Added["A"] || len(b.Jobs) != 2 || len(b.Jobs["A"]) != 1 {
		t.Fatal(b)
	}
	mustSync(t, w.Execute(f, b))
	if f.records["A"].Task["title"] != "A" || f.records["A"].Task["importance"] != 7 || f.records["B"].Task["importance"] != 15 || w.changes("D")["importance"] != 3 || f.writes != 2 {
		t.Fatal(f, w.changes("D"))
	}
	mustSync(t, w.Move("C", "first", ""))
	b = prepare(t, w, f, "B")
	if w.Execute(f, b) == nil || f.writes != 2 {
		t.Fatal(b)
	}
}

func TestScopedDriftIsolation(t *testing.T) {
	w, f := setup(t)
	mustSync(t, w.Pull(f))
	w.Docs["A"].Task["title"] = "edit"
	b := prepare(t, w, f, "A")
	f.records["B"].Task["title"] = "independent"
	mustSync(t, w.Execute(f, b))
	if f.writes != 1 {
		t.Fatal(f.writes)
	}
	w.Docs["A"].Task["title"] = "second"
	s, err := w.Scope(nil, "A", false)
	mustSync(t, err)
	b = w.Prepare(f, s)
	f.records["C"].Task["parent"] = "A"
	if !errors.Is(w.Execute(f, b), ErrDrift) || f.writes != 1 {
		t.Fatal(f.writes)
	}
}
func TestProjectedNeighborKeepsLocalRank(t *testing.T) {
	w, f := sparse(t)
	mustSync(t, w.Pull(f))
	mustSync(t, w.Move("A", "first", ""))
	mustSync(t, w.Move("B", "before", "C"))
	b := prepare(t, w, f, "A")
	mustSync(t, w.Execute(f, b))
	if w.changes("B")["importance"] != 7 || w.changes("C")["importance"] != 15 {
		t.Fatal(w.changes("B"), w.changes("C"))
	}
}

func TestUnsafeProjectBatch(t *testing.T) {
	w, f := setup(t)
	w.Fields["projects"] = "bidirectional"
	r := f.records["A"]
	r.Task["projects"] = module.ProjectRoles(10, nil)
	r.Children = []string{"B"}
	f.records["A"] = r
	mustSync(t, w.Pull(f))
	w.Docs["A"].Task["projects"] = module.ProjectRoles(20, []int{10})
	w.Docs["C"].Task["title"] = "later"
	b := prepare(t, w, nil)
	if w.Execute(f, b) == nil || f.writes != 1 || f.records["C"].Task["title"] != "later" || w.changes("A")["projects"] == nil {
		t.Fatal(b, f.writes)
	}
	w.Docs["A"].Task["projects"] = module.ProjectRoles(10, []int{20})
	mustSync(t, w.Execute(f, prepare(t, w, f, "A")))
	if f.writes != 2 || !equal(f.records["A"].Task["projects"], module.ProjectRoles(10, []int{20})) {
		t.Fatal(f)
	}
	w.Docs["C"].Task["projects"] = module.ProjectRoles(10, nil)
	if len(prepare(t, w, nil, "C").Problems) == 0 {
		t.Fatal("missing projects")
	}
}

func TestUnavailableSiblingStopsReorder(t *testing.T) {
	w, f := sparse(t)
	w.Fields["parent"] = "bidirectional"
	r := f.records["A"]
	r.Children = []string{"B", "C", "X"}
	f.records["A"] = r
	for _, k := range []string{"B", "C"} {
		f.records[k].Task["parent"] = "A"
	}
	mustSync(t, w.Pull(f))
	w.Missing = map[string]string{"X": "403"}
	mustSync(t, w.Move("B", "first", ""))
	s, err := w.Scope(nil, "A", true)
	mustSync(t, err)
	b := w.Prepare(f, s)
	if len(b.Problems) == 0 || w.Execute(f, b) == nil || f.writes != 0 {
		t.Fatal(b)
	}
}

type uncertainTransfer struct{ *transferCaller }

func (c uncertainTransfer) Call(op string, r module.Request) (module.Response, error) {
	res, err := c.transferCaller.Call(op, r)
	if op == "push" {
		return res, errors.New("response lost")
	}
	return res, err
}

func TestTransferRetryReadsBeforeWriting(t *testing.T) {
	w, f := setup(t)
	f.records["A"].Task["depends_on"] = []string{"B"}
	mustSync(t, w.Pull(f))
	w.Docs["A"].Task["depends_on"] = []string{}
	w.Docs["C"].Task["depends_on"] = []string{"B"}
	c := &transferCaller{fake: f}
	b := prepare(t, w, c, "A", "C")
	if w.Execute(uncertainTransfer{c}, b) == nil || !errors.Is(w.Execute(c, b), ErrDrift) {
		t.Fatal(c.sent)
	}
	mustSync(t, w.Pull(c))
	mustSync(t, w.Execute(c, prepare(t, w, c, "A")))
	if !slices.Equal(c.sent, []string{"C", "A"}) {
		t.Fatal(c.sent)
	}
}

type rejectLast struct{ *fake }

func (c rejectLast) Call(op string, r module.Request) (module.Response, error) {
	if op == "validate" && r.Task["key"] == "C" {
		return module.Response{}, errors.New("invalid change")
	}
	return c.fake.Call(op, r)
}
func TestValidateEntireBatch(t *testing.T) {
	w, f := setup(t)
	mustSync(t, w.Pull(f))
	w.Docs["A"].Task["title"] = "first"
	w.Docs["C"].Task["title"] = "last"
	c := rejectLast{f}
	b := prepare(t, w, c)
	if len(b.Problems) == 0 || w.Execute(c, b) == nil || f.writes != 0 {
		t.Fatal(b, f.writes)
	}
}

type failedWrite struct {
	*fake
	op, key string
	err     error
}

func (c failedWrite) Call(op string, r module.Request) (module.Response, error) {
	if op == c.op && r.Task["key"] == c.key {
		return module.Response{}, c.err
	}
	return c.fake.Call(op, r)
}

func TestIndependentWriteFailures(t *testing.T) {
	for _, tc := range []struct {
		op     string
		err    error
		writes int
	}{{"validate", module.ErrRejected, 1}, {"push", module.ErrRejected, 1}, {"push", errors.New("response lost"), 0}} {
		w, f := setup(t)
		c := failedWrite{f, tc.op, "A", tc.err}
		w.Fields["projects"] = "bidirectional"
		f.records["A"].Task["projects"] = module.ProjectRoles(10, nil)
		mustSync(t, w.Pull(c))
		w.Docs["A"].Task["projects"] = module.ProjectRoles(0, nil)
		w.Docs["C"].Task["title"] = "independent"
		err := w.Execute(c, prepare(t, w, c))
		if err == nil || f.writes != tc.writes || w.changes("A")["projects"] == nil || (tc.writes == 0 && !strings.Contains(err.Error(), "pull")) {
			t.Fatal(tc, err, f.writes)
		}
		w.Close()
	}
}

func TestRejectedGroup(t *testing.T) {
	for _, tc := range []struct {
		op, key string
		writes  int
	}{
		{"validate", "A", 1},
		{"push", "C", 1},
		{"push", "A", 2},
	} {
		w, f := setup(t)
		f.records["A"].Task["depends_on"] = []string{"B"}
		c := failedWrite{f, tc.op, tc.key, module.ErrRejected}
		mustSync(t, w.Pull(c))
		w.Docs["A"].Task["depends_on"] = []string{}
		w.Docs["C"].Task["depends_on"] = []string{"B"}
		w.Docs["B"].Task["title"] = "independent"
		err := w.Execute(c, prepare(t, w, c))
		if err == nil || f.writes != tc.writes || f.records["B"].Task["title"] != "independent" || (tc.writes == 2 && !strings.Contains(err.Error(), "pull")) {
			t.Fatal(tc, err, f.writes)
		}
		w.Close()
	}
	w, f := sparse(t)
	mustSync(t, w.Pull(f))
	mustSync(t, w.Move("A", "first", ""))
	c := failedWrite{f, "validate", "C", module.ErrRejected}
	if err := w.Execute(c, prepare(t, w, c)); err == nil || f.writes != 0 {
		t.Fatal(err, f.writes)
	}
}

func TestPartialReorderStopsIndependentWrite(t *testing.T) {
	w, f := sparse(t)
	mustSync(t, w.Pull(f))
	mustSync(t, w.Move("A", "before", "B"))
	w.Docs["C"].Task["title"] = "independent"
	c := failedWrite{f, "push", "B", module.ErrRejected}
	err := w.Execute(c, prepare(t, w, c))
	if err == nil || !strings.Contains(err.Error(), "pull") || f.writes != 1 {
		t.Fatal(err, f.writes)
	}
}
