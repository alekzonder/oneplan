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
		module.Main(module.Description{Name: "fixture", Fields: map[string]string{"title": "bidirectional", "description": "bidirectional", "planning_status": "local", "importance": "bidirectional"}}, fixture)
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
	for range 2 {
		t.Chdir(t.TempDir())
		t.Setenv("ONEPLAN_TEST_DATABASE", filepath.Join(t.TempDir(), "records.json"))
		run("init")
		if err = os.WriteFile("oneplan.yaml", []byte("module: fixture\nparams: {}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		id := strings.Fields(run("create", "Write tests", "--planning-status", "ready"))[0]
		run("sync")
		if !strings.Contains(run("status"), "draft") {
			t.Fatal("draft lost")
		}
		run("publish", id)
		if got := run("show", id); !strings.Contains(got, "T-1") {
			t.Fatal(got)
		}
		run("show", "T-1")
		run("update", "T-1", "--title", "Test the release")
		run("sync")
		if result := run("ready", "--json"); !strings.Contains(result, "T-1") {
			t.Fatal(result)
		}
		run("sync")
		if result := run("diff", "--json"); !strings.Contains(result, `"changes":[]`) {
			t.Fatal(result)
		}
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
