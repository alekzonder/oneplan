package workspace

import (
	"strings"
	"testing"

	"github.com/alekzonder/oneplan/pkg/module"
)

func TestDemoteRejectsParents(t *testing.T) {
	w, f := setup(t)
	w.Fields["projects"] = "bidirectional"
	f.records["A"].Task["projects"] = module.ProjectRoles(10, nil)
	mustSync(t, w.Pull(f))
	s, err := w.Scope([]string{"A"}, "", false)
	mustSync(t, err)
	reject := func() {
		t.Helper()
		_, err := w.projectChanges(s, "demote", 10, false)
		if err == nil || !strings.Contains(err.Error(), "children") || !equal(w.Docs["A"].Task["projects"], module.ProjectRoles(10, nil)) {
			t.Fatal(err, w.Docs["A"])
		}
	}
	w.Docs["B"].Task["parent"] = w.Docs["A"].Task["id"]
	reject()
	delete(w.Docs["B"].Task, "parent")
	r := w.Records["A"]
	r.Children = []string{"unavailable"}
	w.Records["A"] = r
	reject()
}

func TestProjectTreeMembership(t *testing.T) {
	w, f := projectFixture(t)
	mustSync(t, w.Pull(f))
	s, err := w.Scope(nil, "project:10", false)
	mustSync(t, err)
	rows, err := w.projectChanges(s, "add", 30, true)
	mustSync(t, err)
	if len(rows) != 2 || rows[0]["key"] != "A" || rows[1]["key"] != "B" || w.Docs["project:10"].Task["projects"] != nil {
		t.Fatal(rows)
	}
	for _, k := range []string{"A", "B"} {
		if !equal(w.Docs[k].Task["projects"], module.ProjectRoles(10, []int{30, 42})) {
			t.Fatal(w.Docs[k].Task)
		}
	}
}

func TestMoveMarkedRoot(t *testing.T) {
	w, f := projectFixture(t)
	mustSync(t, w.Pull(f))
	mustSync(t, w.Edit("update", "A", Task{"as_project": true}))
	mustSync(t, w.Move("project:10", "after", "A"))
	if rank(w.Docs["A"]) != 1 || rank(w.Docs["project:10"]) != 2 || rank(w.Docs["project:20"]) != 3 {
		t.Fatal(rank(w.Docs["A"]), rank(w.Docs["project:10"]), rank(w.Docs["project:20"]))
	}
	mustSync(t, w.Move("A", "after", "project:20"))
	if rank(w.Docs["A"]) != 3 || !equal(w.Docs["A"].Task["projects"], module.ProjectRoles(10, []int{42})) {
		t.Fatal(w.Docs["A"].Task)
	}
}
