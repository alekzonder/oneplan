package planning

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/alekzonder/oneplan/pkg/module"
	"gopkg.in/yaml.v3"
)

func TestWorkingProjects(t *testing.T) {
	v := snapshot()
	if err := yaml.Unmarshal([]byte("personal_project: project:10"), &v.Config); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte("personal_project: 0"), &Config{}); err == nil {
		t.Fatal("accepted zero")
	}
	for _, key := range []string{"project:10", "project:42", "project:50"} {
		v.Remote[key] = module.Record{Task: module.Task{"key": key, "title": key, "importance": 88, "status": "active"}}
		v.Local[key] = module.Task{"key": key, "importance": 7, "title": key}
	}
	v.add("root", "", 1, "gate")
	v.add("leaf", "root", 1)
	v.add("gate", "", 1)
	for _, tasks := range []module.Task{v.Local["root"], v.Remote["root"].Task} {
		tasks["projects"] = module.ProjectRoles(10, []int{42})
	}
	for _, tasks := range []module.Task{v.Local["leaf"], v.Remote["leaf"].Task} {
		tasks["projects"] = module.ProjectRoles(50, []int{10})
	}
	checkProjectRows(t, v)
}

func checkProjectRows(t *testing.T, v View) {
	t.Helper()
	for _, args := range [][]string{{"list", "--published"}, {"tree"}, {"tree", "--tracker"}, {"graph", "--published"}, {"blocked", "--published"}, {"explain", "leaf", "--project", "50"}} {
		rows := run(t, v, args...).Tasks
		i := slices.IndexFunc(rows, func(r row) bool { return r.Key == "leaf" })
		if i < 0 {
			t.Fatal(args, rows)
		}
		r := rows[i]
		p, s := module.Projects(r.Projects)
		if p != 50 || len(s) != 0 || !slices.Equal(r.AncestorProjects, []int{42}) || r.Standalone || r.WorkingProject == nil || r.WorkingProject.Key != "project:42" || r.WorkingProject.Status != "active" || !slices.Equal(r.Path, []int{7, 1, 1}) || r.Ready || !slices.Contains(r.Depends, "gate") {
			t.Fatal(args, r)
		}
		if args[0] == "tree" && (len(rows) != 4 || r.Depth != 2) {
			t.Fatal(rows)
		}
	}
	if rows := run(t, v, "list", "--projects", "--published").Tasks; len(rows) != 1 || rows[0].Key != "project:42" {
		t.Fatal(rows)
	}
	if rows := run(t, v, "list", "--roots").Tasks; len(rows) != 2 || !rows[0].Standalone {
		t.Fatal(rows)
	}
	if p, _ := module.Projects(run(t, v, "show", "root").Tasks[0].Task["projects"]); p != 10 {
		t.Fatal(p)
	}
	checkProjectReady(t, v)
}

func checkProjectReady(t *testing.T, v View) {
	t.Helper()
	v.state("gate", "closed")
	if rows := run(t, v, "ready", "--project", "42").Tasks; len(rows) != 0 {
		t.Fatal(rows)
	}
	if rows := run(t, v, "ready", "--project", "50").Tasks; len(rows) != 1 || rows[0].Key != "leaf" {
		t.Fatal(rows)
	}
	var b bytes.Buffer
	report, _ := v.query("ready", "", options{})
	if err := v.print(&b, "ready", report, options{}); err != nil || !bytes.Contains(b.Bytes(), []byte("project:42 / root")) {
		t.Fatal(b.String(), err)
	}
}

func TestMarkedTicketAndStandalone(t *testing.T) {
	v := snapshot()
	v.Config.PersonalProject = 10
	v.Local["local"] = module.Task{"id": "local", "type": "project", "importance": 4, "status": "open"}
	v.add("T", "", 1)
	v.Local["T"]["as_project"] = true
	v.Local["T"]["importance"] = 3
	v.Remote["T"].Task["projects"] = module.ProjectRoles(42, nil)
	v.Remote["T"].Task["status"] = "review"
	v.Remote["T"].Task["status_start_time"] = "2026-01-01T10:00:00Z"
	v.state("T", "in_progress")
	v.add("child", "T", 1)
	v.add("alone", "", 2)
	v.Remote["alone"].Task["projects"] = module.ProjectRoles(10, []int{42, 43})
	if rows := run(t, v, "list", "--projects").Tasks; len(rows) != 2 || rows[1].ID != "local" {
		t.Fatal(rows)
	}
	rows := run(t, v, "list", "--published", "--roots").Tasks
	if len(rows) != 2 || !rows[0].Standalone || rows[1].Status != "review" || rows[1].StatusStartTime != "2026-01-01T10:00:00Z" || rows[1].Key != "T" || rows[1].Ready {
		t.Fatal(rows)
	}
	rows = run(t, v, "ready", "--published").Tasks
	if len(rows) != 2 || !slices.Equal(rows[0].Path, []int{1}) || rows[1].WorkingProject.Key != "T" || !slices.Equal(rows[1].Path, []int{3, 1}) {
		t.Fatal(rows)
	}
}

func TestUnassignedProject(t *testing.T) {
	v := snapshot()
	v.add("Z", "", 2)
	v.add("A", "", 1)
	v.add("alone", "", 3)
	for k, id := range map[string]int{"Z": 10, "A": 42} {
		v.Remote[k].Task["projects"] = module.ProjectRoles(id, nil)
		key := WorkProject(v.Remote[k].Task, 0)
		v.Remote[key] = module.Record{Task: module.Task{"key": key, "importance": 99}}
		v.Local[key] = module.Task{"key": key}
	}
	rows := run(t, v, "ready", "--published").Tasks
	if len(rows) != 3 || rows[0].Key != "alone" || rows[1].Key != "Z" || rows[1].WorkingProject.Importance != nil {
		t.Fatal(rows)
	}
	data, err := json.Marshal(rows[1])
	if err != nil || !bytes.Contains(data, []byte(`"path":[null,1]`)) || !bytes.Contains(data, []byte(`"status_start_time":null`)) {
		t.Fatal(string(data), err)
	}
}
