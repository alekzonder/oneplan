package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alekzonder/oneplan/pkg/module"
)

type snapshotCaller struct{ module.Response }

func (c snapshotCaller) Call(string, module.Request) (module.Response, error) { return c.Response, nil }

func TestUnavailableParentAndBlocker(t *testing.T) {
	w, f := setup(t)
	w.Fields["parent"] = "bidirectional"
	r := f.records["A"]
	r.Selected = false
	r.Descendant = true
	r.Task["parent"] = "X-1"
	f.records["A"] = r
	f.records["B"].Task["parent"] = "A"
	f.records["B"].Task["depends_on"] = []string{"X-2"}
	c := snapshotCaller{module.Response{Records: f.records, Missing: map[string]string{"X-1": "forbidden", "X-2": "not found"}}}
	mustSync(t, w.Pull(c))
	for _, k := range []string{"A", "B"} {
		if !strings.HasPrefix(w.Docs[k].Path, "unresolved/X-1/") {
			t.Fatal(w.Docs[k])
		}
	}
	if !strings.HasPrefix(w.Docs["C"].Path, "tasks/") || len(w.Problems) > 0 {
		t.Fatal(w.Docs, w.Problems)
	}
	notes := filepath.Join(filepath.Dir(w.Docs["A"].Path), "docs")
	mustSync(t, os.MkdirAll(notes, 0700))
	putFile(t, filepath.Join(notes, "test.md"), "material")
	w.Close()
	w, err := Open()
	mustSync(t, err)
	defer w.Close()
	if w.Scale == nil || w.Scale.Max != 100 {
		t.Fatal(w.Snapshot)
	}
	c.Records["X-1"] = Record{Selected: true, Task: Task{"key": "X-1", "title": "Parent", "type": "task", "status": "open"}}
	delete(c.Missing, "X-1")
	mustSync(t, w.Pull(c))
	if !strings.HasPrefix(w.Docs["B"].Path, "tasks/") {
		t.Fatal(w.Docs["B"])
	}
	expectFile(t, filepath.Join(filepath.Dir(w.Docs["A"].Path), "docs", "test.md"), "material")
	if err := w.Edit("update", "C", Task{"parent": "wrong"}); err == nil {
		t.Fatal("unconfirmed parent allowed")
	}
}

func TestProjectRoleEdits(t *testing.T) {
	for _, test := range []struct {
		op        string
		id        int
		secondary bool
		want      any
	}{
		{"add", 42, true, module.ProjectRoles(10, []int{20, 42})},
		{"add", 20, true, module.ProjectRoles(10, []int{20})},
		{"add", 10, true, module.ProjectRoles(10, []int{20})},
		{"set", 20, false, module.ProjectRoles(20, nil)},
		{"set", 42, false, module.ProjectRoles(42, []int{20})},
		{"remove", 10, false, module.ProjectRoles(0, []int{20})},
		{"remove", 20, false, module.ProjectRoles(10, []int{20})},
		{"remove", 10, true, module.ProjectRoles(10, []int{20})},
		{"remove", 20, true, module.ProjectRoles(10, nil)},
	} {
		got := module.ProjectRoles(10, []int{20})
		for range 2 {
			var err error
			got, err = editRoles(got, test.op, test.id, test.secondary)
			if err != nil || !equal(got, test.want) {
				t.Fatal(test, got, err)
			}
		}
	}
	if got, err := editRoles(module.ProjectRoles(0, nil), "add", 42, true); err != nil || !equal(got, module.ProjectRoles(0, []int{42})) {
		t.Fatal(got, err)
	}
}

func TestConfirm(t *testing.T) {
	for answer, want := range map[string]bool{"\n": false, "y": false, "n\n": false, "": false, "Y\n": true, "yes\n": true} {
		var prompt strings.Builder
		if got := confirm(strings.NewReader(answer), &prompt); got != want || prompt.String() != "Push changes? [y/N] " {
			t.Fatal(answer, prompt.String())
		}
	}
}

func TestDiskDriftStopsPush(t *testing.T) {
	w, f := setup(t)
	mustSync(t, w.Pull(f))
	mustSync(t, w.Edit("update", "A", Task{"title": "preview"}))
	s, err := w.Scope([]string{"A"}, "", false)
	mustSync(t, err)
	b := w.Prepare(f, s)
	data, err := os.ReadFile("oneplan.yaml")
	mustSync(t, err)
	d := w.Docs["A"]
	putFile(t, d.Path, strings.Replace(string(d.original), "preview", "later", 1))
	if err = w.sendPreview(f, b, data); !errors.Is(err, ErrDrift) || f.writes != 0 {
		t.Fatal(err, f.writes)
	}
}
