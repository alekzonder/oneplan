package planning

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"testing"

	"github.com/alekzonder/oneplan/pkg/module"
	"github.com/spf13/cobra"
)

func snapshot() View {
	return View{Local: map[string]module.Task{}, Remote: map[string]module.Record{}, Time: "2026-12-30T12:00:00Z"}
}

func (v View) add(key, parent string, rank int, deps ...any) {
	task := module.Task{"key": key, "title": key, "importance": rank, "parent": parent, "depends_on": deps}
	v.Remote[key] = module.Record{Task: task, Selected: true, State: "open"}
	v.Local[key] = maps.Clone(task)
	v.Local[key]["planning_status"] = "ready"
}

func (v View) state(key, state string) {
	r := v.Remote[key]
	r.State = state
	v.Remote[key] = r
}

func run(t *testing.T, v View, args ...string) report {
	t.Helper()
	var buf bytes.Buffer
	root := &cobra.Command{Use: "oneplan"}
	root.SetOut(&buf)
	root.SetArgs(args)
	jsonOut := true
	root.AddCommand(Commands(func() (View, error) { return v, nil }, &jsonOut)...)
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	var result report
	if err := json.Unmarshal(buf.Bytes(), &result); err != nil || result.Snapshot != v.Time {
		t.Fatalf("%s: %v", buf.String(), err)
	}
	return result
}

func expectReady(t *testing.T, v View, keys ...string) {
	t.Helper()
	var got []string
	for _, task := range run(t, v, "ready").Tasks {
		got = append(got, task.Key)
	}
	if !slices.Equal(keys, got) {
		t.Fatalf("ready = %v, want %v", got, keys)
	}
}

func TestQueue(t *testing.T) {
	v := snapshot()
	v.add("A", "", 99)
	v.add("A1", "A", 99)
	v.add("A1.1", "A1", 99)
	v.state("A1.1", "in_progress")
	v.add("A1.2", "A1", 98, "A1.1")
	v.add("A1.3", "A1", 97, "A1.2")
	v.add("A1.4", "A1", 96)
	v.add("A2", "A", 98, "A1")
	v.add("A2.1", "A2", 99)
	v.add("B", "", 98)
	v.add("B1", "B", 99)
	v.add("B1.1", "B1", 99)
	v.add("B1.2", "B1", 98)
	v.add("TASK-7", "", 97)
	expectReady(t, v, "A1.4", "B1.1", "B1.2", "TASK-7")
	v.state("A1.1", "closed")
	expectReady(t, v, "A1.2", "A1.4", "B1.1", "B1.2", "TASK-7")
	v.add("urgent", "B", 105)
	v.add("urgent2", "A", 100)
	v.add("unknown", "", 110, "missing")
	expectReady(t, v, "urgent", "urgent2", "A1.2", "A1.4", "B1.1", "B1.2", "TASK-7")
}

func TestUnconfirmedRemoval(t *testing.T) {
	v := snapshot()
	v.add("child", "story", 99)
	v.add("story", "", 99, "gate")
	v.Local["story"]["depends_on"] = []any{}
	expectReady(t, v)
	v.add("gate", "", 98)
	v.state("gate", "unknown")
	expectReady(t, v)
	v.state("gate", "closed")
	expectReady(t, v, "child")
	v.Local["child"]["depends_on"] = []any{"missing"}
	expectReady(t, v)
	if task := run(t, v, "explain", "child").Tasks[0]; len(task.Warnings) == 0 || len(task.Reasons) == 0 {
		t.Fatal(task)
	}
}

func TestCycles(t *testing.T) {
	v := snapshot()
	v.add("A", "P", 99)
	v.add("P", "", 99, "B")
	v.add("B", "", 99, "A")
	v.add("C", "D", 99)
	v.add("D", "C", 99)
	if got := Cycles(v.Local); len(got) != 2 {
		t.Fatal(got)
	}
	expectReady(t, v)
}

func TestTreeAndDependencyViews(t *testing.T) {
	v := snapshot()
	v.add("A", "", 99)
	v.add("B", "A", 98, "C")
	v.add("C", "", 97)
	v.Local["tasks/draft.md"] = module.Task{"parent": "B"}
	if got := run(t, v, "tree").Tasks; len(got) != 4 || got[2].Key != "tasks/draft.md" || got[2].Depth != 2 {
		t.Fatal(got)
	}
	if got := run(t, v, "tree", "--tracker").Tasks; len(got) != 3 {
		t.Fatal(got)
	}
	if got := run(t, v, "dep", "tree", "B").Tasks; len(got) != 2 || got[1].Key != "C" {
		t.Fatal(got)
	}
}

func TestProjectPathsAndAssignment(t *testing.T) {
	v := snapshot()
	v.Remote["project:7"] = module.Record{Task: module.Task{"importance": 99.0}}
	v.add("first", "", 2)
	v.Remote["first"].Task["projects"] = []any{"project:7"}
	v.add("second", "", 98)
	v.add("ambiguous", "", 99)
	v.Remote["ambiguous"].Task["projects"] = []any{"project:8", "project:7"}
	v.add("assigned", "", 99)
	v.Remote["assigned"].Task["assignee"] = "me"
	v.add("conflict", "", 99)
	v.Conflicts = map[string]string{"conflict": "title"}
	expectReady(t, v, "first", "second", "ambiguous")
	r := v.Remote["assigned"]
	r.Mine = true
	v.Remote["assigned"] = r
	expectReady(t, v, "first", "assigned", "second", "ambiguous")
}

func TestDraftAndTrackerTree(t *testing.T) {
	v := snapshot()
	v.Local["tasks/new.md"] = module.Task{"title": "new", "planning_status": "draft", "importance": 98}
	if got := run(t, v, "check").Tasks; len(got) != 0 {
		t.Fatal(got)
	}
	v.add("A", "", 99)
	if got := run(t, v, "tree").Tasks[0]; got.Planning != "ready" {
		t.Fatal(got)
	}
	if got := run(t, v, "tree", "--tracker").Tasks[0]; got.Planning != "" {
		t.Fatal(got)
	}
}

func TestMalformedLinksBlock(t *testing.T) {
	v := snapshot()
	v.add("A", "", 99)
	v.Local["A"]["depends_on"] = "B"
	expectReady(t, v)
}

func Example() {
	v := snapshot()
	v.add("TASK-7", "", 97)
	v.Local["TASK-7"]["title"] = "Check metrics"
	v.Remote["TASK-7"].Task["title"] = "Check metrics"
	root := &cobra.Command{Use: "oneplan"}
	root.SetOut(os.Stdout)
	root.SetArgs([]string{"ready"})
	root.AddCommand(Commands(func() (View, error) { return v, nil }, new(bool))...)
	if err := root.Execute(); err != nil {
		panic(err)
	}
	// Output:
	// snapshot 2026-12-30T12:00:00Z
	// TASK-7 Check metrics open planning=ready [ready] [97]
}

func TestPlanningFilters(t *testing.T) {
	v := snapshot()
	v.add("root", "", 99)
	v.add("branch", "root", 98)
	v.add("leaf", "branch", 97)
	v.add("A", "", 96)
	if got := run(t, v, "ready", "--limit", "1").Tasks; len(got) != 1 || got[0].Key != "leaf" {
		t.Fatal(got)
	}
	if got := run(t, v, "tree", "--depth", "1").Tasks; len(got) != 3 || got[2].Key != "branch" {
		t.Fatal(got)
	}
	if got := run(t, v, "tree", "branch", "--depth", "0").Tasks; len(got) != 1 || got[0].Key != "branch" {
		t.Fatal(got)
	}
}

func TestScopedGraphAndReverse(t *testing.T) {
	v := snapshot()
	v.add("story", "", 99, "gate")
	v.add("a", "story", 97)
	v.add("b", "story", 98)
	v.add("gate", "", 96, "start")
	v.add("start", "", 95)
	v.add("other", "", 94, "other")
	graph := run(t, v, "graph", "story")
	if len(graph.Tasks) != 5 || len(graph.Cycles) > 0 {
		t.Fatal(graph)
	}
	var stages [][]string
	for _, item := range graph.Tasks {
		if item.Stage < 1 {
			t.Fatal(item)
		}
		if item.Stage > len(stages) {
			stages = append(stages, nil)
		}
		stages[item.Stage-1] = append(stages[item.Stage-1], item.Key)
	}
	if len(stages) != 3 || stages[0][0] != "start" || stages[1][0] != "gate" || !slices.Contains(stages[2], "a") || !slices.Contains(stages[2], "b") {
		t.Fatal(stages)
	}
	if got := run(t, v, "dep", "tree", "start", "--reverse").Tasks; len(got) != 5 || got[1].Key != "gate" || got[4].Depth != 2 {
		t.Fatal(got)
	}
	if got := run(t, v, "dep", "tree", "other", "--reverse").Tasks; len(got) != 1 {
		t.Fatal(got)
	}
}

func TestGraphUnknownAndInheritedCycle(t *testing.T) {
	v := snapshot()
	v.add("child", "story", 99)
	v.add("story", "", 99, "gate")
	v.add("gate", "", 98, "child")
	v.add("other", "", 97, "unknown")
	graph := run(t, v, "graph", "child")
	if len(graph.Cycles) == 0 || len(graph.Tasks) != 2 {
		t.Fatal(graph)
	}
	for _, item := range run(t, v, "graph").Tasks {
		if item.Stage != 0 {
			t.Fatal(item)
		}
	}
}
func TestProjectTreeAndLegacyRank(t *testing.T) {
	v := snapshot()
	v.Remote["project:7"] = module.Record{Task: module.Task{"key": "project:7", "type": "project", "importance": 98}}
	v.add("OLD", "", 100)
	v.add("NEW", "", 99)
	v.Local["OLD"]["tracker"] = "https://tracker.yandex.ru/OLD"
	for _, task := range []module.Task{v.Local["OLD"], v.Remote["OLD"].Task} {
		task["projects"] = []string{"project:7"}
	}
	rows := run(t, v, "tree", "project:7").Tasks
	if len(rows) != 2 || rows[1].Depth != 1 || rows[1].Parent != "" {
		t.Fatal(rows)
	}
	expectReady(t, v, "NEW", "OLD")
	if len(run(t, v, "explain", "OLD").Tasks[0].Warnings) == 0 {
		t.Fatal("missing legacy rank warning")
	}
}
