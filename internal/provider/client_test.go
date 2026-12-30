package provider

import (
	"os"
	"path/filepath"
	"testing"
)

func TestContract(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, desc := range []string{`{"name":"fake","protocol":2,"fields":{"a":"local"}}`, `{"name":"fake","protocol":1,"fields":{"a":"local"},"params_schema":{"required":["token"]}}`} {
		if err := os.WriteFile(filepath.Join(dir, "oneplan-fake"), []byte("#!/bin/sh\necho '"+desc+"'"), 0700); err != nil {
			t.Fatal(err)
		}
		if _, err := Open([]byte("module: fake")); err == nil {
			t.Fatal(desc)
		}
	}
}
