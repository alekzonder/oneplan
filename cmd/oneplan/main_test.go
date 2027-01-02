package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alekzonder/oneplan/internal/workspace"
	"github.com/alekzonder/oneplan/pkg/module"
)

// Run this test binary as a real module process to exercise the wire format.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "oneplan-fixture" {
		module.Main(module.Description{Name: "fixture", Fields: map[string]string{"title": "bidirectional", "description": "bidirectional", "planning_status": "local", "importance": "bidirectional", "projects": "bidirectional", "parent": "bidirectional", "depends_on": "bidirectional", "status": "pull"}}, fixture)
		return
	}
	os.Exit(m.Run())
}
func fixture(op string, r module.Request) (module.Response, error) {
	db := os.Getenv("ONEPLAN_TEST_DATABASE")
	res := module.Response{Records: map[string]module.Record{}}
	if data, err := os.ReadFile(db); err == nil {
		if err = json.Unmarshal(data, &res.Records); err != nil {
			return res, err
		}
	}
	if r.Task["as_project"] != nil || r.Changes["as_project"] != nil {
		return res, fmt.Errorf("local project marker sent to module")
	}
	if op != "push" {
		return res, nil
	}
	k := "T-1"
	rec, exists := res.Records[k]
	if r.Create == exists {
		return res, fmt.Errorf("unexpected create")
	}
	if !exists {
		rec = module.Record{Task: module.Task{"key": k}, State: "open", Selected: true}
	}
	rec.Version += "1"
	for f, v := range r.Changes {
		rec.Task[f] = v
	}
	res.Records[k] = rec
	res.Key = k
	b, err := json.Marshal(res.Records)
	if err != nil {
		return res, err
	}
	return res, os.WriteFile(db, b, 0600)
}
func TestDailyWorkflow(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(exe, filepath.Join(dir, "oneplan-fixture")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ONEPLAN_MODULES_DIR", dir)
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	run := func(args ...string) string {
		t.Helper()
		c := root()
		var b bytes.Buffer
		c.SetOut(&b)
		c.SetArgs(args)
		if err := c.Execute(); err != nil {
			t.Fatalf("%v: %v %s", args, err, b.String())
		}
		return b.String()
	}
	for i := range 2 {
		t.Chdir(t.TempDir())
		t.Setenv("ONEPLAN_TEST_DATABASE", filepath.Join(t.TempDir(), "records.json"))
		run("init")
		if err = os.WriteFile("oneplan.yaml", []byte("module: fixture\nparams: {}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		args := []string{"create", "Write tests", "--planning-status", "ready"}
		if i == 1 {
			args = append(args, "--as-project")
		}
		id := strings.Fields(run(args...))[0]
		run("sync")
		if !strings.Contains(run("status"), "draft") {
			t.Fatal("draft lost")
		}
		run("publish", id)
		if got := run("show", id); !strings.Contains(got, "T-1") {
			t.Fatal(got)
		}
		run("show", "T-1")
		if i == 1 {
			checkProjectMarker(t, run, id)
		}
		run("update", "T-1", "--title", "Test the release")
		if got := run("sync", "--json"); !strings.Contains(got, `"sent":false`) || !strings.Contains(run("diff"), "Test the release") {
			t.Fatal(got)
		}
		got := run("sync", "--yes", "--json")
		var result struct {
			Sent    bool
			Changes []struct{ Base, Push module.Task }
		}
		if json.Unmarshal([]byte(got), &result) != nil || !result.Sent || len(result.Changes) != 1 ||
			result.Changes[0].Base["title"] != "Write tests" || result.Changes[0].Push["title"] != "Test the release" {
			t.Fatal(got)
		}
		if result := run("ready", "--json"); !strings.Contains(result, "T-1") {
			t.Fatal(result)
		}
		run("sync")
		if result := run("diff", "--json"); !strings.Contains(result, `"changes":[]`) {
			t.Fatal(result)
		}
	}
}

func checkProjectMarker(t *testing.T, run func(...string) string, id string) {
	t.Helper()
	run("pull")
	for _, marked := range []bool{true, false, true} {
		w, err := workspace.Open()
		if err != nil {
			t.Fatal(err)
		}
		d := w.Docs["T-1"]
		w.Close()
		if d == nil || d.Task["id"] != id || d.Task["type"] != "task" || strings.HasPrefix(d.Path, "projects/") != marked {
			t.Fatal(d)
		}
		if value, ok := d.Task["as_project"]; ok != marked || marked && value != true {
			t.Fatal(d.Task)
		}
		run("update", id, fmt.Sprintf("--as-project=%t", !marked))
	}
	if got := run("diff", "--json"); !strings.Contains(got, `"changes":[]`) {
		t.Fatal(got)
	}
}

func TestRecoverRejectedCreate(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := workspace.Init(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("tasks/0001-x-abcd.md", []byte("---\nid: abcd\nslug: x\nimportance: 1\ntitle: X\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".oneplan/state/base.json", []byte(`{"Pending":{"abcd":""}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for i, args := range [][]string{{"recover", "abcd"}, {"recover", "abcd", "T-1", "--not-created"}, {"recover", "abcd", "--not-created"}} {
		c := root()
		c.SetArgs(args)
		if err := c.Execute(); (err == nil) != (i == 2) {
			t.Fatalf("%v: %v", args, err)
		}
	}
}

func TestShortIDs(t *testing.T) {
	t.Chdir(t.TempDir())
	run := func(args ...string) string {
		t.Helper()
		c := root()
		var b bytes.Buffer
		c.SetOut(&b)
		c.SetArgs(args)
		if err := c.Execute(); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return strings.TrimSpace(b.String())
	}
	run("init")
	if got := run("list"); got != "No tasks." {
		t.Fatal(got)
	}
	api := strings.Fields(run("create", "API", "--importance", "99", "--planning-status", "ready"))[0]
	tests := strings.Fields(run("create", "Tests", "--importance", "97"))[0]
	if len(api) != 4 || len(tests) != 4 || api == tests {
		t.Fatal(api, tests)
	}
	run("dep", "add", tests, api)
	run("update", tests, "--planning-status", "ready")
	if got := run("list"); !strings.Contains(got, tests) || strings.Contains(got, "snapshot") || strings.Contains(got, "waits for") {
		t.Fatal(got)
	}
	if got := run("ready"); !strings.HasPrefix(got, api+" ") || strings.Contains(got, "\n") {
		t.Fatal(got)
	}
	if got := run("explain", tests); !strings.Contains(got, "waits for "+api) {
		t.Fatal(got)
	}
	run("dep", "remove", tests, api)
	run("move", tests, "--before", api)
	if got := run("ready", "--limit", "1"); !strings.HasPrefix(got, tests+" ") {
		t.Fatal(got)
	}
	run("show", api)
	if err := os.Rename("tasks/0002-api-"+api+".md", "tasks/backend.md"); err != nil {
		t.Fatal(err)
	}
	run("show", api)
	var result struct{ ID string }
	if err := json.Unmarshal([]byte(run("create", "Tests", "--json")), &result); err != nil || len(result.ID) != 4 || result.ID == tests {
		t.Fatal(err, result)
	}
	run("show", result.ID)
}

func TestIDEWorkspace(t *testing.T) {
	t.Chdir(t.TempDir())
	invoke := func(args ...string) (string, error) {
		c := root()
		var b bytes.Buffer
		c.SetOut(&b)
		c.SetArgs(args)
		err := c.Execute()
		return strings.TrimSpace(b.String()), err
	}
	run := func(args ...string) string {
		t.Helper()
		got, err := invoke(args...)
		if err != nil {
			t.Fatalf("%v: %s (%v)", args, got, err)
		}
		return got
	}
	create := func(title string, args ...string) string {
		var result struct{ ID string }
		raw := run(append([]string{"create", title, "--json"}, args...)...)
		if err := json.Unmarshal([]byte(raw), &result); err != nil || result.ID == "" {
			t.Fatal(raw)
		}
		return result.ID
	}
	run("init")
	p := create("Возвраты", "--type", "project", "--slug", "refunds")
	s := create("Обработка", "--type", "story", "--parent", p)
	if _, err := invoke("update", s, "--as-project"); err == nil {
		t.Fatal("accepted child as project")
	}
	a := create("Контракт", "--parent", s, "--planning-status", "ready")
	b := create("Тесты", "--parent", s, "--planning-status", "ready")
	run("dep", "add", b, a)
	rootDir := "projects/0001-refunds-" + p
	child := rootDir + "/0001-obrabotka-" + s
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	read(rootDir + "/0000-project.md")
	read(child + "/0000-story.md")
	if got := read(child + "/0002-testy-" + b + ".md"); !strings.Contains(got, a) || strings.Contains(got, "./") {
		t.Fatal(got)
	}
	if _, err := invoke("done", p); err == nil {
		t.Fatal("closed active children")
	}
	run("start", a)
	if got := run("ready", "--json"); !strings.Contains(got, `"tasks":[]`) {
		t.Fatal(got)
	}
	run("done", a)
	if got := run("ready"); !strings.Contains(got, b) {
		t.Fatal(got)
	}
	run("reopen", a)
	read(child + "/0002-kontrakt-" + a + ".md")
	run("expand", a)
	docs := child + "/0002-kontrakt-" + a + "/docs"
	if err := os.MkdirAll(docs, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docs+"/note.md", []byte("notes"), 0600); err != nil {
		t.Fatal(err)
	}
	run("done", p, "--recursive")
	if got := run("list"); got != "No tasks." {
		t.Fatal(got)
	}
	if got := run("list", "--completed"); !strings.Contains(got, a) {
		t.Fatal(got)
	}
	run("reopen", p)
	run("reopen", s)
	run("reopen", a)
	if got := read(child + "/0001-kontrakt-" + a + "/docs/note.md"); got != "notes" {
		t.Fatal(got)
	}
	if got := run("organize", "--dry-run"); got != "" {
		t.Fatal(got)
	}
}

func TestPublishedProjectWorkflow(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(exe, filepath.Join(dir, "oneplan-fixture")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ONEPLAN_MODULES_DIR", dir)
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	db := filepath.Join(dir, "records.json")
	t.Setenv("ONEPLAN_TEST_DATABASE", db)
	run := func(args ...string) string {
		t.Helper()
		cmd := root()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%v: %s %v", args, out.String(), err)
		}
		return out.String()
	}
	run("init")
	if err = os.WriteFile("oneplan.yaml", []byte("module: fixture\nparams: {}\nplanning:\n  project: 42\n"), 0600); err != nil {
		t.Fatal(err)
	}
	records := map[string]module.Record{}
	for _, k := range []string{"T-1", "T-2"} {
		records[k] = module.Record{Selected: true, State: "open", Version: "1", Task: module.Task{"key": k, "title": k + " title", "description": "", "status": "new", "projects": module.ProjectRoles(10, nil)}}
	}
	data, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(db, data, 0600); err != nil {
		t.Fatal(err)
	}
	run("pull")
	for _, args := range []string{
		"project list T-1",
		"task project add T-1 42",
		"task project set T-1 42 --secondary",
		"task project remove T-1 10 --secondary=false",
		"task project remove T-1 42 --primary --secondary",
		"task project remove T-1 42 --new-primary 10",
		"task project list T-1 --skip-unavailable",
		"task project demote T-1 42",
	} {
		bad := root()
		bad.SetArgs(strings.Fields(args))
		if bad.Execute() == nil {
			t.Fatalf("accepted %s", args)
		}
	}
	bad := root()
	bad.SetArgs([]string{"task", "project", "add", "", "42", "--tree", "--secondary"})
	if bad.Execute() == nil || strings.Contains(run("task", "project", "list", "T-1"), "[42]") {
		t.Fatal("empty tree changed workspace")
	}
	run("update", "T-1", "--planning-status", "ready")
	run("update", "T-2", "--title", "Unrelated change")
	run("create", "Local", "--planning-status", "ready")
	if !strings.Contains(run("ready", "--all"), "Local") || !strings.Contains(run("ready", "--published"), "T-1") {
		t.Fatal("config override")
	}
	run("task", "project", "add", "T-1", "42", "--secondary")
	run("task", "project", "add", "T-1", "42", "--secondary")
	if !strings.Contains(run("task", "project", "list", "T-1"), "secondary [42]") || strings.Contains(run("ready"), "T-1") {
		t.Fatal("pending membership affected readiness")
	}
	got := run("sync", "T-1")
	if strings.Contains(got, "Unrelated change") || !strings.Contains(got, "projects") || !strings.Contains(run("diff", "T-1"), "projects") {
		t.Fatal(got)
	}
	run("push", "T-1")
	if got := run("ready", "--limit", "1"); !strings.Contains(got, "T-1") || strings.Contains(got, "Local") {
		t.Fatal(got)
	}
	if !strings.Contains(run("diff"), "Unrelated change") {
		t.Fatal("unselected change lost")
	}
	run("task", "project", "remove", "T-1", "42", "--secondary")
	run("sync", "-y", "--tree", "T-1")
	if got := run("ready"); strings.Contains(got, "T-1") {
		t.Fatal(got)
	}

	checkProjectClearing(t, run)
	checkProjectDemotion(t, run)
}

func checkProjectDemotion(t *testing.T, run func(...string) string) {
	t.Helper()
	run("task", "project", "add", "T-2", "42", "--secondary")
	for range 2 {
		got := run("task", "project", "demote", "T-2", "10")
		if !strings.Contains(got, "primary 10, secondary []") || !strings.Contains(got, "primary none, secondary [10 42]") {
			t.Fatal(got)
		}
	}
}

func checkProjectClearing(t *testing.T, run func(...string) string) {
	t.Helper()
	var listing struct{ Tasks []struct{ ID string } }
	if err := json.Unmarshal([]byte(run("task", "project", "list", "T-1", "--json")), &listing); err != nil || len(listing.Tasks) != 1 || listing.Tasks[0].ID == "" {
		t.Fatal(listing, err)
	}
	id := listing.Tasks[0].ID
	run("task", "project", "set", id, "20", "--primary", "--tree", "--skip-unavailable")
	run("task", "project", "remove", id, "20")
	run("task", "project", "add", id, "42", "--secondary")
	if got := run("task", "project", "list", "T-1"); !strings.Contains(got, "primary 10, secondary []") || !strings.Contains(got, "primary none, secondary [42]") {
		t.Fatal(got)
	}
	run("task", "project", "remove", id, "42", "--secondary")
	run("push", id)
	if got := run("task", "project", "list", id); strings.Count(got, "primary none, secondary []") != 2 {
		t.Fatal(got)
	}
	run("pull")
	for range 2 {
		run("task", "project", "add", id, "42", "--secondary")
	}
	if got := run("task", "project", "list", id); !strings.Contains(got, "primary none, secondary [42]") {
		t.Fatal(got)
	}
}

func TestGuide(t *testing.T) {
	source, err := os.ReadFile("../../skills/oneplan/SKILL.md")
	dir := t.TempDir()
	t.Chdir(dir)
	var out bytes.Buffer
	run := func(args ...string) error {
		out.Reset()
		cmd := root()
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		return cmd.Execute()
	}
	if e := run("guide"); e != nil {
		t.Fatal(e)
	}
	if err != nil {
		t.Fatal(err)
	}
	_, body, ok := bytes.Cut(source, []byte("\n---\n\n"))
	if !ok || len(body) == 0 || !bytes.Equal(out.Bytes(), body) {
		t.Fatal("guide differs from skill body")
	}
	if err := run("guide", "extra"); err == nil {
		t.Fatal("unexpected argument accepted")
	}
	if err := run("--help"); err != nil || !strings.Contains(out.String(), "  guide ") {
		t.Fatal(err, out.String())
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
