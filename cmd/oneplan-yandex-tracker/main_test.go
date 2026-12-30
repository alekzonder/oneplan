package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alekzonder/oneplan/pkg/module"
)

func testClient(t *testing.T, handler http.HandlerFunc) *client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "OAuth secret" || r.Header.Get("X-Org-ID") != "org" {
			t.Error("wrong credentials")
		}
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	c, err := newClient(module.Task{"api_url": srv.URL + "/", "token": "secret", "organization": "org", "queries": []any{"A", "B"}})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPull(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/myself":
			fmt.Fprint(w, `{"trackerUid":12}`)
		case "/statuses":
			fmt.Fprint(w, `[{"id":1,"key":"open","type":"new"},{"key":"done","type":"done"}]`)
		case "/issues/_search":
			w.Header().Set("X-Total-Pages", "2")
			fmt.Fprintf(w, `[{"key":"X-%s","version":1,"summary":"test","status":{"key":"open"},"assignee":{"id":"12"}}]`, r.URL.Query().Get("page"))
		case "/issues/X-1/links":
			fmt.Fprint(w, `[{"id":"7","type":{"id":"dependent","inward":"depends on"},"direction":"inward","object":{"key":"X-3"}},{"id":"9","type":{"id":"dependent"},"direction":"outward","object":{"key":"X-4"}}]`)
		case "/issues/X-3":
			fmt.Fprint(w, `{"key":"X-3","summary":"ctx","resolvedAt":"2024-01-01T01:00:00.000+0300","version":2,"status":{"key":"done"},"parent":{"key":"X-1"},"project":{"primary":{"id":"4"}}}`)
		case "/issues/X-2/links", "/issues/X-3/links":
			fmt.Fprint(w, "[]")
		case "/projects/4":
			fmt.Fprint(w, `{"id":"4","name":"project"}`)
		case "/issues/X-5":
			w.WriteHeader(403)
		case "/issues/X-6":
			w.WriteHeader(404)
		default:
			t.Error(r.URL)
			w.WriteHeader(500)
		}
	})
	res, err := c.read(true, []string{"X-5", "X-6"})
	if err != nil {
		t.Fatal(err)
	}
	a, b, ctx := res.Records["X-1"], res.Records["X-2"], res.Records["X-3"]
	if ctx.CompletedAt != "2023-12-31T22:00:00Z" {
		t.Fatal(ctx)
	}
	if len(res.Records) != 4 || !a.Mine || !a.Selected || !b.Selected || a.Links["X-3"] != "7" || ctx.Selected || ctx.State != "closed" || a.State != "open" || len(res.Missing) != 2 || res.Missing["X-5"] == res.Missing["X-6"] {
		t.Fatal(res)
	}
}

func TestPartial(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/myself":
			fmt.Fprint(w, `{"trackerUid":12}`)
		case "/statuses":
			fmt.Fprint(w, `[]`)
		case "/issues/_search":
			w.Header().Set("X-Total-Pages", "2")
			if r.URL.Query().Get("page") == "1" {
				fmt.Fprint(w, `[{"key":"X-1","version":1,"summary":"test"}]`)
			} else {
				http.Error(w, "secret", 500)
			}
		default:
			fmt.Fprint(w, "[]")
		}
	})
	res, err := c.read(true, nil)
	if err == nil || !res.Partial || strings.Contains(err.Error(), "secret") {
		t.Fatal(res, err)
	}
}

func TestWrite(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PATCH" || r.URL.RequestURI() != "/issues/X-1?version=3" {
			t.Error(r.Method, r.URL)
		}
		var body module.Task
		if json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 1 || body["summary"] != "new" {
			t.Error(body)
		}
		w.WriteHeader(409)
	})
	req := module.Request{Task: module.Task{"key": "X-1", "planning_status": "ready"}, Changes: module.Task{"title": "new"}, Version: "3"}
	_, err := c.write(req, true)
	if err == nil || !strings.Contains(err.Error(), "409") {
		t.Fatal(err)
	}
	for _, field := range []string{"status", "priority", "projects", "assignee", "planning_status", "custom"} {
		if description.Fields[field] == "bidirectional" {
			t.Error(field)
		}
		req.Changes = module.Task{field: "x"}
		if _, err := c.write(req, true); err == nil {
			t.Error(field)
		}
	}
}

func TestTimeout(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	c.http.Timeout = 40 * time.Millisecond
	if _, err := c.read(false, []string{"X-1"}); err == nil {
		t.Fatal("timeout ignored")
	}
}

func TestCreate(t *testing.T) {
	creates := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/queues/X/fields":
			fmt.Fprint(w, `[{"id":"summary","schema":{"required":true}}]`)
		case "/issues/X-1":
			fmt.Fprint(w, `{"key":"X-1","version":4}`)
		case "/issues":
			creates++
			var body module.Task
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 3 || body["summary"] != "new" || body["queue"] != "X" || body["parent"] != "X-1" {
				t.Error(body)
			}
			fmt.Fprint(w, `{"key":"X-2"}`)
		default:
			w.WriteHeader(404)
		}
	})
	req := module.Request{Task: module.Task{"queue": "X", "planning_status": "draft"}, Create: true, Changes: module.Task{"title": "new", "parent": "X-1"}}
	if _, err := c.write(req, false); err != nil || creates != 0 {
		t.Fatal(err)
	}
	res, err := c.write(req, true)
	if err != nil || res.Key != "X-2" || creates != 1 {
		t.Fatal(res, err)
	}
	req.Changes["importance"] = 77
	if _, err := c.write(req, true); err == nil || creates != 1 {
		t.Fatal("unwritable importance ignored")
	}
}

func TestReplaceLink(t *testing.T) {
	added, removed := false, false
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /issues/X-1", "GET /issues/X-3":
			fmt.Fprintf(w, `{"key":%q,"version":3,"summary":"test"}`, strings.TrimPrefix(r.URL.Path, "/issues/"))
		case "GET /issues/X-1/links":
			links := []string{`{"id":7,"type":{"id":"relates"},"object":{"key":"X-4"}}`}
			if !removed {
				links = append(links, `{"id":4,"type":{"id":"dependent"},"direction":"inward","object":{"key":"X-2"}}`)
			}
			if added {
				links = append(links, `{"id":6,"type":{"id":"dependent"},"direction":"inward","object":{"key":"X-3"}}`)
			}
			fmt.Fprintf(w, "[%s]", strings.Join(links, ","))
		case "POST /issues/X-1/links":
			var body module.Task
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["issue"] != "X-3" || body["relationship"] != "depends on" {
				t.Error(body)
			}
			added = true
		case "DELETE /issues/X-1/links/4":
			if !added {
				t.Error("removed before replacement")
			}
			removed = true
		default:
			t.Error(r.Method, r.URL)
			w.WriteHeader(500)
		}
	})
	req := module.Request{Task: module.Task{"key": "X-1"}, Version: "3", Links: map[string]string{"X-2": "9"}, Changes: module.Task{"depends_on": []any{"X-3"}}}
	if _, err := c.write(req, true); err == nil || added || removed {
		t.Fatal("stale link was accepted")
	}
	req.Links["X-2"] = "4"
	if _, err := c.write(req, true); err != nil || !added || !removed {
		t.Fatal(err)
	}
}

func TestEmptyOrUnstableSearch(t *testing.T) {
	for _, tc := range []struct {
		pages, body string
		valid       bool
	}{
		{"0", "[]", true},
		{"1", "[]", true},
		{"", "[]", false},
		{"2", `[{"key":"X-1"}]`, false},
		{"1", "null", false},
	} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Total-Pages", tc.pages)
			fmt.Fprint(w, tc.body)
		})
		if err := c.search("Queue: X", map[string]issue{}); (err == nil) != tc.valid {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestConfiguredEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept-Language") != "ru" || r.URL.Path != "/custom/v7/issues/_search" || r.URL.Query().Get("perPage") != "17" {
			t.Error(r.URL, r.Header.Get("Accept-Language"))
		}
		w.Header().Set("X-Total-Pages", "1")
		fmt.Fprint(w, "[]")
	}))
	defer srv.Close()
	c, err := newClient(module.Task{"api_url": srv.URL + "/custom/v7/", "timeout": "3s", "language": "ru", "page_size": 17})
	if err != nil {
		t.Fatal(err)
	}
	if c.http.Timeout != 3*time.Second {
		t.Fatal(c.http.Timeout)
	}
	if err = c.search("A", map[string]issue{}); err != nil {
		t.Fatal(err)
	}
}
func TestInvalidEndpoint(t *testing.T) {
	for _, raw := range []string{"", "/v3", "http://example.org", "https://secret@example.org", "https://example.org?secret", "https://example.org/#secret", "https://%zz"} {
		if _, err := newClient(module.Task{"api_url": raw}); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal(err)
		}
	}
	for _, params := range []module.Task{{"timeout": "0s"}, {"timeout": "invalid"}, {"page_size": -1}} {
		params["api_url"] = "https://example.org/v3"
		if _, err := newClient(params); err == nil {
			t.Fatal(params)
		}
	}
}
