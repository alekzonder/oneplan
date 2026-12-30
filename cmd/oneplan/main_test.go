package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
		if err = os.WriteFile(".oneplan/config.yaml", []byte("module: fixture\nparams: {}\n"), 0600); err != nil {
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
		run("show", "tasks/write-tests.md")
		run("update", "T-1", "--importance", "85")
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
	if err := os.MkdirAll(".oneplan/.state", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(".oneplan/tasks", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".oneplan/tasks/x.md", []byte("---\ntitle: X\n---\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(".oneplan/.state/base.json", []byte(`{"Pending":{"tasks/x.md":""}}`), 0600); err != nil {
		t.Fatal(err)
	}
	for i, args := range [][]string{{"recover", "tasks/x.md"}, {"recover", "tasks/x.md", "T-1", "--not-created"}, {"recover", "tasks/x.md", "--not-created"}} {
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
	run("show", "tasks/api.md")
	if err := os.Rename(".oneplan/tasks/api.md", ".oneplan/tasks/backend.md"); err != nil {
		t.Fatal(err)
	}
	run("show", api)
	var result struct{ ID string }
	if err := json.Unmarshal([]byte(run("create", "Tests", "--json")), &result); err != nil || len(result.ID) != 4 || result.ID == tests {
		t.Fatal(err, result)
	}
	run("show", result.ID)
}
