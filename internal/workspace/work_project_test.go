package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alekzonder/oneplan/pkg/module"
)

func projectFixture(t *testing.T) (*Workspace, *fake) {
	t.Helper()
	w, f := setup(t)
	w.Fields["projects"] = "bidirectional"
	w.Order.Descending = true
	for _, p := range []string{"project:10", "project:20", "project:42"} {
		f.records[p] = Record{Task: Task{"key": p, "title": "Project " + p, "type": "project", "status": "active"}, State: "unknown"}
	}
	for _, k := range []string{"A", "B", "C"} {
		id := 10
		if k == "C" {
			id = 20
		}
		f.records[k].Task["projects"] = module.ProjectRoles(id, []int{42})
		f.records[k].Task["importance"] = 90
	}
	f.records["B"].Task["importance"] = 85
	return w, f
}

func TestWorkProjectDocuments(t *testing.T) {
	w, f := projectFixture(t)
	mustSync(t, w.Pull(f))
	a, b := w.Docs["project:10"], w.Docs["project:20"]
	if a == nil || b == nil || w.Docs["project:42"] != nil || rank(a) != 0 || rank(b) != 0 {
		t.Fatal(w.Docs)
	}
	if !strings.HasPrefix(w.Docs["A"].Path, filepath.Dir(a.Path)+"/") || len(w.orderDiagnostics()) != 0 {
		t.Fatal(w.Docs["A"].Path, w.orderDiagnostics())
	}
	id := a.Task["id"]
	putFile(t, filepath.Join(filepath.Dir(a.Path), "docs", "note.md"), "keep")
	a.Task["description"] = "my notes"
	mustSync(t, w.Move("project:20", "first", ""))
	f.records["project:10"].Task["title"] = "Changed"
	mustSync(t, w.Pull(f))
	if rank(a) != 2 || rank(b) != 1 || len(w.report(true)) != 0 {
		t.Fatal(a, b, w.report(true))
	}
	mustSync(t, w.Push(f, ""))
	if f.writes != 0 || len(w.Problems) > 0 {
		t.Fatal(f.writes, w.Problems)
	}
	w.Close()
	if err := os.Rename(".oneplan", ".previous"); err != nil {
		t.Fatal(err)
	}
	w = openStorage(t)
	w.Fields = map[string]string{"title": "bidirectional", "description": "bidirectional", "projects": "bidirectional", "importance": "bidirectional", "type": "bidirectional", "status": "pull", "depends_on": "bidirectional"}
	w.Order = &module.Order{Descending: true, Independent: true, Max: 100}
	mustSync(t, w.Pull(f))
	a = w.Docs["project:10"]
	if rank(a) != 2 || a.Task["id"] != id || a.Task["title"] != "Changed" || a.Task["description"] != "my notes" {
		t.Fatal(a)
	}
	expectFile(t, filepath.Join(filepath.Dir(a.Path), "docs", "note.md"), "keep")
}

func TestSiblingProjectBoundary(t *testing.T) {
	w, f := projectFixture(t)
	mustSync(t, w.Pull(f))
	mustSync(t, w.Move("B", "first", ""))
	b := prepare(t, w, f, "B")
	if len(b.Jobs) != 2 || b.Jobs["A"] == nil || b.Jobs["C"] != nil || len(b.Problems) > 0 {
		t.Fatal(b)
	}
	mustSync(t, w.Execute(f, b))
	if f.writes != 2 || f.records["C"].Task["importance"] != 90 {
		t.Fatal(f)
	}
}

func TestRegroupOnPull(t *testing.T) {
	w, f := projectFixture(t)
	f.records["project:20"].Task["title"] = "開発"
	mustSync(t, w.Pull(f))
	if w.Docs["project:20"].Task["slug"] != "project-20" {
		t.Fatal(w.Docs["project:20"])
	}
	mustSync(t, w.Move("project:10", "first", ""))
	w.Docs["C"].Task["id"] = "zzzz"
	w.Docs["B"].Task["id"] = "aaaa"
	f.records["A"].Task["projects"] = module.ProjectRoles(20, nil)
	f.records["A"].Task["importance"] = 80
	mustSync(t, w.Pull(f))
	if rank(w.Docs["C"]) != 1 || rank(w.Docs["A"]) != 2 {
		t.Fatal(w.Docs)
	}
	f.records["B"].Task["projects"] = module.ProjectRoles(20, nil)
	mustSync(t, w.Pull(f))
	if rank(w.Docs["B"]) != 2 || rank(w.Docs["A"]) != 3 {
		t.Fatal(w.Docs)
	}
	w.config.PersonalProject = 10
	mustSync(t, w.Pull(f))
	if rank(w.Docs["project:20"]) != 1 || w.group("project:10") == w.group("project:20") {
		t.Fatal(w.Docs)
	}
}

func TestMovePublishedMarkedProjects(t *testing.T) {
	w, f := projectFixture(t)
	mustSync(t, w.Pull(f))
	for _, k := range []string{"A", "B"} {
		mustSync(t, w.Edit("update", k, Task{"as_project": true}))
	}
	mustSync(t, w.Move("B", "first", ""))
	mustSync(t, w.Pull(f))
	b := prepare(t, w, f, "B")
	if len(b.Jobs) != 2 || b.Jobs["A"] == nil || b.Jobs["B"] == nil || len(b.Problems) > 0 {
		t.Fatal(b, w.Problems)
	}
	mustSync(t, w.Execute(f, b))
	if f.writes != 2 || f.records["B"].Task["importance"] != 90 {
		t.Fatal(f)
	}
}
