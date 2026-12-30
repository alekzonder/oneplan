package management

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/alekzonder/oneplan/internal/provider"
	"github.com/spf13/cobra"
)

func TestManagedModuleDiscovery(t *testing.T) {
	asset := "oneplan-demo_" + runtime.GOOS + "_" + runtime.GOARCH
	const script = "#!/bin/sh\necho '{\"name\":\"demo\",\"protocol\":1,\"fields\":{\"title\":\"pull\"},\"params_schema\":{}}'\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/repo/releases":
			fmt.Fprintf(w, `[{"tag_name":"v1.0.0","assets":[{"name":"%s","url":"http://%s/mod"},{"name":"checksums.txt","url":"http://%s/sums"}]}]`, asset, r.Host, r.Host)
		case "/mod":
			fmt.Fprint(w, script)
		case "/sums":
			fmt.Fprintf(w, "%x  %s\n", sha256.Sum256([]byte(script)), asset)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	t.Setenv("ONEPLAN_MODULES_DIR", t.TempDir())
	t.Setenv("ONEPLAN_GITHUB_API", srv.URL)
	t.Setenv("GITHUB_TOKEN", "")
	for _, test := range []struct{ args, want string }{
		{"module install owner/repo demo@1.0.0", "installed demo v1.0.0"},
		{"module update", "up to date"},
	} {
		cmd := &cobra.Command{Use: "oneplan"}
		cmd.AddCommand(Commands()...)
		cmd.SetArgs(strings.Fields(test.args))
		var out bytes.Buffer
		cmd.SetOut(&out)
		if err := cmd.Execute(); err != nil || !strings.Contains(out.String(), test.want) {
			t.Fatalf("%s: %v %q", test.args, err, out.String())
		}
	}
	if _, err := provider.Open([]byte("module: demo\nparams: {}\n")); err != nil {
		t.Fatal(err)
	}
}
