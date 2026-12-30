package provider

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alekzonder/oneplan/pkg/module"
)

func TestContract(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, desc := range []string{`{"name":"fake","protocol":2,"fields":{"a":"local"}}`, `{"name":"fake","protocol":3,"fields":{"a":"local"},"params_schema":{"required":["token"]}}`} {
		if err := os.WriteFile(filepath.Join(dir, "oneplan-fake"), []byte("#!/bin/sh\necho '"+desc+"'"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := Open([]byte("module: fake")); err == nil {
			t.Fatal(desc)
		}
	}
}

func TestIncompleteRead(t *testing.T) {
	dir := t.TempDir()
	c := Client{path: filepath.Join(dir, "oneplan-demo")}
	for _, body := range []string{
		`{"records":{}}`,
		`{"records":{},"missing":{"X-1":""}}`,
		`{"records":{"X-1":{"task":{"key":"X-1","type":"project"}}},"missing":{"X-1":"forbidden"}}`,
		`{"records":{"X-1":{"task":{"key":"X-1","title":"Test","description":"","projects":[]},"version":"1"}}}`,
	} {
		if err := os.WriteFile(c.path, []byte("#!/bin/sh\necho '"+body+"'"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Call("pull", module.Request{Keys: []string{"X-1"}}); err == nil {
			t.Error(body)
		}
	}
}

func TestDefinitiveRejection(t *testing.T) {
	c := Client{path: filepath.Join(t.TempDir(), "oneplan-demo")}
	for _, op := range []string{"validate", "push", "pull"} {
		if err := os.WriteFile(c.path, []byte("#!/bin/sh\necho '{\"error\":\"unsupported\",\"rejected\":true}'"), 0700); err != nil {
			t.Fatal(err)
		}
		_, err := c.Call(op, module.Request{})
		if errors.Is(err, module.ErrRejected) != (op != "pull") {
			t.Fatal(op, err)
		}
	}
}
