package planning

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/alekzonder/oneplan/pkg/module"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func TestPublishedSelection(t *testing.T) {
	v := snapshot()
	v.Config = Config{Project: 42}
	v.Order = &module.Order{Descending: true}
	v.Remote["project:10"] = module.Record{Task: module.Task{"importance": 20}}
	v.add("root", "", 90)
	v.Remote["root"].Task["projects"] = module.ProjectRoles(10, []int{42, 25})
	v.add("hidden", "root", 90)
	v.add("leaf", "root", 20)
	v.Local["leaf"]["id"] = "meoz"
	v.Aliases = map[string]string{"meoz": "leaf"}
	r := v.Remote["leaf"]
	r.Selected = false
	r.Descendant = true
	r.Task["projects"] = map[string]any{"primary": 10, "secondary": []int{42, 42}}
	v.Remote["leaf"] = r
	v.Local["leaf"]["projects"] = module.ProjectRoles(25, nil)
	v.Local["leaf"]["parent"] = "hidden"
	v.Local["leaf"]["depends_on"] = []string{"hidden"}
	v.Local["leaf"]["importance"] = 1
	v.add("last", "root", 0)
	v.Remote["last"].Task["projects"] = module.ProjectRoles(42, nil)
	v.Local["todo"] = module.Task{"id": "todo", "status": "open", "importance": 1, "planning_status": "ready"}
	got := run(t, v, "ready", "--limit", "1").Tasks
	if len(got) != 1 || got[0].Key != "leaf" || !slices.Equal(got[0].Path, []int{1, 1, 2}) || !slices.Equal(got[0].AncestorProjects, []int{10, 25, 42}) {
		t.Fatal(got)
	}
	if p, s := module.Projects(got[0].Projects); p != 10 || !slices.Equal(s, []int{42}) {
		t.Fatal(got)
	}
	if rows := run(t, v, "ready", "--published", "--project", "project:42").Tasks; len(rows) != 2 || rows[1].Key != "last" || rows[1].Path[2] != 3 {
		t.Fatal(rows)
	}
	if rows := run(t, v, "ready", "--published").Tasks; len(rows) != 3 || rows[0].Key != "hidden" {
		t.Fatal(rows)
	}
	if rows := run(t, v, "ready", "--all").Tasks; len(rows) != 2 || rows[0].ID != "todo" || rows[0].Key != "" {
		t.Fatal(rows)
	}
	if item := run(t, v, "explain", "meoz").Tasks[0]; !item.Ready || item.Parent != "root" {
		t.Fatal(item)
	}
	if item := run(t, v, "explain", "hidden").Tasks[0]; item.Ready || !slices.Contains(item.Reasons, "outside project 42") {
		t.Fatal(item)
	}
	if rows := run(t, v, "blocked").Tasks; len(rows) != 1 || rows[0].Key != "root" {
		t.Fatal(rows)
	}
	r.Descendant = false
	v.Remote["leaf"] = r
	if item := run(t, v, "explain", "meoz", "--published").Tasks[0]; item.Ready || !slices.Contains(item.Reasons, "outside snapshot selection") {
		t.Fatal(item)
	}
}

func TestPublishedGraph(t *testing.T) {
	v := snapshot()
	v.add("P", "", 1, "gate")
	v.add("A", "P", 1)
	v.add("gate", "", 2)
	v.Remote["A"].Task["projects"] = module.ProjectRoles(42, nil)
	v.Local["P"]["depends_on"] = []string{}
	v.Local["A"]["parent"] = ""
	v.Local["draft"] = module.Task{"id": "draft", "parent": "A", "status": "open", "importance": 1}
	delete(v.Local, "gate")
	rows := run(t, v, "graph", "--project", "42").Tasks
	if len(rows) != 2 || rows[0].Key != "gate" || !rows[0].Context || rows[0].ID != "" || rows[1].Ready || rows[1].Depends[0] != "gate" {
		t.Fatal(rows)
	}
	v.state("gate", "closed")
	if rows := run(t, v, "ready", "--published").Tasks; len(rows) != 1 || rows[0].Key != "A" {
		t.Fatal(rows)
	}
	expectReady(t, v)
}

func TestExternalScale(t *testing.T) {
	v := snapshot()
	v.Order = &module.Order{Descending: true}
	for i, n := range []int{90, 20, 0, 1} {
		v.add(string(rune('A'+i)), "", n)
	}
	delete(v.Remote["D"].Task, "importance")
	for _, order := range []string{"ABCD", "CBAD"} {
		for i, item := range run(t, v, "ready", "--published").Tasks {
			if item.Key != order[i:i+1] || !slices.Equal(item.Path, []int{i + 1}) || (len(item.Warnings) > 0) != (i == 3) {
				t.Fatal(item)
			}
		}
		v.Order.Descending = false
	}
	v.Remote["A"].Task["importance"] = 20
	v.Local["A"]["id"] = "zzzz"
	v.Local["B"]["id"] = "aaaa"
	if got := run(t, v, "ready", "--published").Tasks; got[1].Key != "B" {
		t.Fatal(got)
	}
}

func TestUnavailableLinks(t *testing.T) {
	v := snapshot()
	v.add("A", "parent", 1)
	v.add("B", "", 1, "gate")
	v.add("C", "", 2)
	r := v.Remote["C"]
	r.Children = []string{"leaf"}
	v.Remote["C"] = r
	v.add("gate", "", 3)
	v.state("gate", "closed")
	v.Local["gate"]["status"] = "done"
	v.add("ok", "", 4)
	v.Missing = map[string]string{"parent": "403", "gate": "404", "leaf": "403"}
	expectReady(t, v, "ok")
	if rows := run(t, v, "ready", "--published").Tasks; len(rows) != 1 || rows[0].Key != "ok" {
		t.Fatal(rows)
	}
	report, _ := v.query("check", "", options{})
	var buf bytes.Buffer
	_ = v.printCheck(&buf, report)
	for key, msg := range map[string]string{"A": "unavailable parent parent (403)", "B": "unavailable dependency gate (404)", "C": "unavailable child leaf (403)"} {
		item := run(t, v, "explain", key, "--published").Tasks[0]
		if !slices.Contains(item.Reasons, msg) || !strings.Contains(buf.String(), msg) {
			t.Fatal(item, buf.String())
		}
	}
}

func TestModes(t *testing.T) {
	for _, value := range []string{"42", "project:42", "0", "-1", "null", "project:", "''", "42x"} {
		var c Config
		err := yaml.Unmarshal([]byte("published_only: true\nproject: "+value), &c)
		valid := value == "42" || value == "project:42"
		if valid != (err == nil) || valid && (c.Project != 42 || !c.PublishedOnly) {
			t.Fatal(value, c, err)
		}
	}
	for _, args := range [][]string{{"ready", "--all", "--project", "42"}, {"blocked", "--all", "--published"}, {"explain", "x", "--project", ""}, {"graph", "--project", "x"}, {"ready", "--published"}} {
		root := &cobra.Command{Use: "oneplan", SilenceErrors: true, SilenceUsage: true}
		v := snapshot()
		if len(args) == 2 {
			v.Time = ""
		}
		root.AddCommand(Commands(func(string) (View, error) { return v, nil }, new(bool))...)
		root.SetArgs(args)
		if err := root.Execute(); err == nil || len(args) == 2 && !strings.Contains(err.Error(), "pull") {
			t.Fatal(args, err)
		}
	}
}

func TestNullIdentities(t *testing.T) {
	v := snapshot()
	v.Local["todo"] = module.Task{"id": "todo", "status": "open", "importance": 1, "depends_on": []string{"A"}}
	v.Remote["A"] = module.Record{Task: module.Task{"title": "gate"}}
	out, err := v.query("graph", "", options{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(out)
	if err != nil || !bytes.Contains(b, []byte(`"id":null,"key":"A"`)) || !bytes.Contains(b, []byte(`"id":"todo","key":null`)) {
		t.Fatal(string(b), err)
	}
}

func TestOnlyPrimaryProjectsRankRoots(t *testing.T) {
	v := snapshot()
	v.Order = &module.Order{Descending: true}
	v.add("A", "", 1)
	v.Remote["project:10"] = module.Record{State: "unknown", Task: module.Task{"importance": 20}}
	v.Remote["project:42"] = module.Record{State: "unknown", Task: module.Task{"importance": 90}}
	for _, task := range []module.Task{v.Local["A"], v.Remote["A"].Task} {
		task["projects"] = module.ProjectRoles(10, []int{42})
	}
	if got := run(t, v, "check").Tasks; len(got) != 0 {
		t.Fatal(got)
	}
	for _, mode := range []string{"--all", "--published"} {
		if item := run(t, v, "ready", mode).Tasks[0]; !slices.Equal(item.Path, []int{1, 1}) {
			t.Fatal(item)
		}
	}
	v.add("B", "", 1)
	for _, task := range []module.Task{v.Local["B"], v.Remote["B"].Task} {
		task["projects"] = module.ProjectRoles(42, nil)
	}
	for _, mode := range []string{"--all", "--published"} {
		if items := run(t, v, "ready", mode).Tasks; items[0].Key != "B" || !slices.Equal(items[1].Path, []int{2, 1}) {
			t.Fatal(items)
		}
	}
}

func TestPausedLeaf(t *testing.T) {
	v := snapshot()
	v.add("A", "", 1)
	v.add("B", "", 2, "A")
	v.state("A", "paused")
	v.Remote["A"].Task["status"] = "onHold"
	v.Local["A"]["status"] = "onHold"
	expectReady(t, v)
	if item := run(t, v, "explain", "A").Tasks[0]; !slices.Contains(item.Reasons, "Status is paused (onHold)") {
		t.Fatal(item)
	}
	if items := run(t, v, "check").Tasks; len(items) != 0 {
		t.Fatal(items)
	}
}

func TestCheckOrderWarnings(t *testing.T) {
	v := snapshot()
	for _, pending := range []bool{false, true} {
		v.OrderDiagnostics = []OrderDiagnostic{{Message: "Duplicate importance 90 on A, B", Pending: pending}}
		out, err := v.query("check", "", options{})
		var buf bytes.Buffer
		if err != nil || (v.printCheck(&buf, out) != nil) != pending || !strings.Contains(buf.String(), "90 on A, B") {
			t.Fatal(buf.String(), err)
		}
	}
}
