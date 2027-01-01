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
		if r.Header.Get("Authorization") != "OAuth secret" || r.Header.Get("X-Org-ID") != "org" && r.Header.Get("X-Cloud-Org-ID") != "org" {
			t.Error("wrong credentials")
		}
		path := strings.TrimPrefix(r.URL.Path, "/v3")
		if path == "/issues/_search" || r.Method == "GET" && issueKey.MatchString(strings.TrimPrefix(path, "/issues/")) {
			const want = "project,summary,description,type,priority,assignee,status,statusType,statusStartTime,resolution,resolvedAt,importance,parent"
			if r.URL.Query().Get("fields") != want {
				t.Errorf("wrong issue fields on %s", r.URL)
			}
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
			fmt.Fprintf(w, `[{"key":"X-%s","version":1,"summary":"test","statusStartTime":"2024-01-02T03:04:05","updatedAt":"2024-01-02T03:04:05Z","status":{"key":"open"},"assignee":{"id":"12"}}]`, r.URL.Query().Get("page"))
		case "/issues/X-1/links":
			fmt.Fprint(w, `[{"id":"7","type":{"id":"dependent","inward":"depends on"},"direction":"inward","object":{"key":"X-3"}},{"id":"9","type":{"id":"dependent"},"direction":"outward","object":{"key":"X-4"}}]`)
		case "/issues/X-3":
			fmt.Fprint(w, `{"key":"X-3","summary":"ctx","statusStartTime":"2024-01-01T01:00:00.123+0300","resolvedAt":"2024-01-01T01:00:00.000+0300","version":2,"status":{"key":"done"},"parent":{"key":"X-1"},"project":{"primary":{"id":"4"}}}`)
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
	if ctx.Task["status_start_time"] != "2024-01-01T01:00:00.123+03:00" || a.Task["status_start_time"] != nil || description.Fields["status_start_time"] != "" {
		t.Fatal(ctx.Task, a.Task, description.Fields)
	}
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
	res, err := c.write(req, true)
	if err == nil || res.Rejected || !strings.Contains(err.Error(), "409") {
		t.Fatal(err)
	}
	for _, field := range []string{"status", "priority", "assignee", "planning_status", "custom"} {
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

func TestBranchExpansion(t *testing.T) {
	counts := map[string]int{}
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		counts[p]++
		switch p {
		case "/myself":
			fmt.Fprint(w, "{}")
		case "/statuses":
			fmt.Fprint(w, "[]")
		case "/issues/_search":
			w.Header().Set("X-Total-Pages", "1")
			fmt.Fprint(w, `[{"key":"X-1","summary":"root","description":"body","type":{"key":"task"},"priority":{"key":"high"},"importance":90,"project":null,"version":1,"parent":{"key":"X-8"}}]`)
		case "/issues/X-2", "/issues/X-4", "/issues/X-7", "/issues/X-8":
			fmt.Fprintf(w, `{"key":%q,"summary":"test","version":1,"project":{"primary":null,"secondary":[]}}`, strings.TrimPrefix(p, "/issues/"))
		case "/issues/X-3":
			fmt.Fprint(w, `{"key":"X-3","summary":"test","version":1,"project":{"primary":{"id":"abc","shortId":10},"secondary":[{"id":"42"},{"id":"42"}]}}`)
		case "/projects/10", "/projects/42":
			fmt.Fprintf(w, `{"id":"long","shortId":%s,"name":"project"}`, strings.TrimPrefix(p, "/projects/"))
		case "/issues/X-1/links", "/issues/X-2/links", "/issues/X-3/links", "/issues/X-8/links":
			fmt.Fprintf(w, `[{"type":{"id":"subtask"},"direction":"outward","object":{"key":"X-%d"}},{"type":{"id":"dependent"},"id":2,"direction":"inward","object":{"key":"X-7"}}]`, int(p[10]-'0')+1)
		case "/issues/X-4/links", "/issues/X-7/links":
			fmt.Fprint(w, `[]`)
		default:
			t.Error(p)
			w.WriteHeader(500)
		}
	})
	res, err := c.read(true, []string{"X-3"})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"X-2", "X-3", "X-4"} {
		if rec := res.Records[key]; rec.Selected || !rec.Descendant {
			t.Fatal(key, rec)
		}
	}
	if !res.Records["X-1"].Selected || res.Records["X-8"].Descendant || res.Records["X-7"].Descendant || len(res.Records) != 8 {
		t.Fatal(res)
	}
	root := res.Records["X-1"]
	if root.Version != "1" {
		t.Fatal(root)
	}
	for field, want := range map[string]string{"description": "body", "type": "task", "priority": "high", "importance": "90", "parent": "X-8"} {
		if module.Text(root.Task[field]) != want {
			t.Errorf("%s: got %v, want %s", field, root.Task[field], want)
		}
	}
	for _, k := range []string{"X-1", "X-2"} {
		if !sameProjects(res.Records[k].Task["projects"], module.ProjectRoles(0, nil)) {
			t.Fatal(k, res.Records[k])
		}
	}
	for path, n := range counts {
		if n != 1 && path != "/issues/_search" {
			t.Error(path, n)
		}
	}
}

func TestProjectWrite(t *testing.T) {
	for _, tc := range []struct {
		name, initial, want, patch string
		children, blocked          bool
	}{
		{"first", "null", `{"primary":{"id":"10"},"secondary":[]}`, `{"project":{"primary":10}}`, false, false},
		{"secondary", `{"primary":{"id":"10"},"secondary":[{"id":"20"}]}`, `{"primary":{"id":"10"},"secondary":[{"id":"42"},{"id":"20"}]}`, `{"project":{"secondary":[20,42]}}`, true, false},
		{"remove", `{"primary":{"id":"10"},"secondary":[{"id":"20"},{"id":"42"}]}`, `{"primary":{"id":"10"},"secondary":[{"id":"42"}]}`, `{"project":{"secondary":[42]}}`, false, false},
		{"promote", `{"primary":{"id":"42"},"secondary":[{"id":"10"}]}`, `{"primary":{"id":"10"},"secondary":[{"id":"42"}]}`, `{"project":{"primary":10,"secondary":[42]}}`, false, false},
		{"cascade", "null", `{"primary":{"id":"10"}}`, "", true, true},
		{"empty roles", `{"primary":null,"secondary":[]}`, `{"primary":null,"secondary":[{"id":"42"}]}`, `{"project":{"secondary":[42]}}`, false, false},
		{"first secondary", "null", `{"primary":null,"secondary":[{"id":"42"}]}`, `{"project":{"secondary":[42]}}`, false, false},
		{"no primary", `{"primary":null,"secondary":[{"id":"20"}]}`, `{"primary":null,"secondary":[{"id":"42"}]}`, `{"project":{"secondary":[42]}}`, true, false},
		{"last secondary", `{"primary":null,"secondary":[{"id":"20"}]}`, "null", `{"project":{"secondary":[]}}`, false, false},
		{"demote", `{"primary":{"id":"10"},"secondary":[]}`, `{"primary":null,"secondary":[{"id":"10"}]}`, `{"project":{"primary":null,"secondary":[10]}}`, false, false},
		{"demote preserves others", `{"primary":{"id":"20"},"secondary":[{"id":30},{"id":10}]}`, `{"primary":null,"secondary":[{"id":30},{"id":10},{"id":"20"}]}`, `{"project":{"primary":null,"secondary":[10,20,30]}}`, false, false},
		{"cloud demote", `{"primary":{"id":"10"},"secondary":[]}`, `{"primary":null,"secondary":[{"id":"10"}]}`, "", false, true},
		{"demote parent", `{"primary":{"id":"10"},"secondary":[]}`, `{"primary":null,"secondary":[{"id":"10"}]}`, "", true, true},
		{"demote loses other", `{"primary":{"id":"10"},"secondary":[{"id":20}]}`, `{"primary":null,"secondary":[{"id":"10"}]}`, "", false, true},
		{"demote adds unrelated", `{"primary":{"id":"10"},"secondary":[]}`, `{"primary":null,"secondary":[{"id":"10"},{"id":"20"}]}`, "", false, true},
		{"clear primary", `{"primary":{"id":"10"},"secondary":[{"id":"20"}]}`, `{"primary":null,"secondary":[{"id":"20"}]}`, "", false, true},
		{"clear all", `{"primary":{"id":"10"},"secondary":[]}`, "null", "", false, true},
		{"incomplete", `{"primary":null}`, `{"primary":null,"secondary":[{"id":"20"}]}`, "", false, true},
		{"unknown", "", `{"primary":{"id":"10"}}`, "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			current := tc.initial
			writes := 0
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /v3/issues/X-1":
					project := ""
					if current != "" && r.URL.Query().Has("fields") {
						project = `,"project":` + current
					}
					fmt.Fprintf(w, `{"key":"X-1","version":%d,"summary":"test"%s}`, 1+writes, project)
				case "GET /v3/issues/X-1/links":
					if tc.children {
						fmt.Fprint(w, `[{"type":{"id":"subtask"},"direction":"outward","object":{"key":"X-2"}}]`)
					} else {
						fmt.Fprint(w, "[]")
					}
				case "PATCH /v3/issues/X-1":
					writes++
					var body any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
					}
					encoded, _ := json.Marshal(body)
					if string(encoded) != tc.patch || r.URL.Query().Get("version") != "1" {
						t.Error(string(encoded), r.URL)
					}
					current = tc.want
					fmt.Fprint(w, `{"key":"X-1"}`)
				default:
					t.Error(r.Method, r.URL)
					w.WriteHeader(500)
				}
			})
			c.base += "/v3"
			c.params["cloud"] = tc.name == "cloud demote"
			before := module.ProjectRoles(0, nil)
			if tc.initial != "" {
				before, _ = readProjects([]byte(tc.initial))
			}
			want, _ := readProjects([]byte(tc.want))
			req := module.Request{Task: module.Task{"key": "X-1"}, Version: "1", Changes: module.Task{"projects": want}, Before: module.Task{"projects": before}}
			if res, err := c.write(req, false); (err != nil) != tc.blocked || writes != 0 || (tc.blocked && tc.name != "unknown" && tc.name != "incomplete") != res.Rejected {
				t.Fatal(err, writes)
			}
			if _, err := c.write(req, true); (err != nil) != tc.blocked {
				t.Fatal(err)
			}
			if tc.blocked {
				if writes != 0 {
					t.Error(writes)
				}
				return
			}
			if _, err := c.write(req, true); err == nil || writes != 1 {
				t.Fatal("accepted stale repeat", err, writes)
			}
			req.Version, req.Before = "2", req.Changes
			if _, err := c.write(req, true); err != nil || writes != 1 {
				t.Fatal(err, writes)
			}
		})
	}
}

func TestProjectConflict(t *testing.T) {
	writes := 0
	code := 200
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /v3/issues/X-1":
			fmt.Fprint(w, `{"key":"X-1","summary":"test","version":1,"project":{"primary":{"id":"10"},"secondary":[{"id":"20"}]}}`)
		case "GET /v3/issues/X-1/links":
			fmt.Fprint(w, "[]")
		case "PATCH /v3/issues/X-1":
			writes++
			w.WriteHeader(code)
			fmt.Fprint(w, `{"key":"X-1"}`)
		default:
			t.Error(r.Method, r.URL)
			w.WriteHeader(500)
		}
	})
	req := module.Request{Task: module.Task{"key": "X-1"}, Version: "1", Changes: module.Task{"projects": module.ProjectRoles(10, []int{42})}, Before: module.Task{"projects": module.ProjectRoles(10, nil)}}
	if _, err := c.write(req, true); err == nil {
		t.Fatal("accepted unversioned endpoint")
	}
	c.base += "/v3"
	if _, err := c.write(req, true); err == nil || writes != 0 {
		t.Fatal("lost concurrent membership", err, writes)
	}
	req.Before["projects"] = module.ProjectRoles(10, []int{20})
	req.Version = "2"
	if _, err := c.write(req, true); err == nil || writes != 0 {
		t.Fatal("accepted stale version", err, writes)
	}
	req.Version = "1"
	if _, err := c.write(req, true); err == nil || writes != 1 {
		t.Fatal("accepted unconfirmed result", err, writes)
	}
	for _, code = range []int{400, 409, 412, 422, 500} {
		res, err := c.write(req, true)
		if err == nil || res.Rejected != (code == 400 || code == 422) {
			t.Fatal(code, err, res)
		}
	}
}

func TestUnavailableRelations(t *testing.T) {
	for code, reason := range map[int]string{403: "forbidden", 404: "not found"} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/myself":
				fmt.Fprint(w, `{"trackerUid":12}`)
			case "/statuses":
				fmt.Fprint(w, "[]")
			case "/issues/_search":
				w.Header().Set("X-Total-Pages", "1")
				fmt.Fprint(w, `[{"key":"X-1","summary":"test","version":1,"parent":{"key":"X-2"},"project":{"primary":{"id":5}}}]`)
			case "/issues/X-1/links":
				fmt.Fprint(w, `[{"id":"12","type":{"id":"dependent"},"direction":"inward","object":{"key":"X-3"}},{"type":{"id":"subtask"},"direction":"outward","object":{"key":"X-4"}}]`)
			case "/issues/X-2", "/issues/X-3", "/issues/X-4", "/projects/5":
				w.WriteHeader(code)
			default:
				t.Error(r.URL)
				w.WriteHeader(500)
			}
		})
		res, err := c.read(true, nil)
		if err != nil || res.Partial || len(res.Records) != 1 || len(res.Missing) != 4 {
			t.Fatal(res, err)
		}
		for _, key := range []string{"X-2", "X-3", "X-4", "project:5"} {
			if res.Missing[key] != reason {
				t.Error(key, res.Missing)
			}
		}
	}
}

func TestMalformedProjects(t *testing.T) {
	for _, raw := range []string{`{}`, `{"secondary":[]}`, `{"id":"12"}`, `{"primary":{}}`, `{"secondary":[{"id":"12"}]}`, `{"primary":{"id":"12"},"secondary":[{}]}`} {
		if _, err := readProjects([]byte(raw)); err == nil {
			t.Error(raw)
		}
	}
}

func TestSecondaryWithoutPrimary(t *testing.T) {
	roles, err := readProjects([]byte(`{"primary":null,"secondary":[{"id":"42"},{"shortId":20},{"id":"42"}]}`))
	got, _ := json.Marshal(roles)
	if err != nil || string(got) != `{"primary":null,"secondary":[20,42]}` {
		t.Fatal(string(got), err)
	}
	for _, raw := range []string{`{"secondary":[{"id":"42"}]}`, `{"primary":null,"secondary":[{"id":"+42"}]}`, `{"primary":null,"unexpected":[]}`} {
		if _, err := readProjects([]byte(raw)); err == nil {
			t.Error(raw)
		}
	}
}

func TestCardStatusAndAssignment(t *testing.T) {
	for _, tc := range []struct {
		who, typ, state string
		mine            bool
	}{
		{`{"id":"alex"}`, `{"key":"paused","id":"done"}`, "paused", true},
		{`{"id":"42"}`, `{"key":"other","id":"inProgress"}`, "in_progress", true},
		{`{"id":"other","cloudUid":"cloud"}`, `{"key":"done"}`, "cancelled", true},
		{`{"id":"other","display":"alex"}`, `{"id":"new"}`, "open", false},
		{"null", `{"key":"future"}`, "unknown", false},
	} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/myself":
				fmt.Fprint(w, `{"login":"alex","trackerUid":42,"cloudUid":"cloud"}`)
			case "/issues/X-1":
				fmt.Fprintf(w, `{"key":"X-1","summary":"test","version":1,"importance":"bad","assignee":%s,"status":{"key":"onHold"},"statusType":%s,"resolution":{"key":"wontfix"}}`, tc.who, tc.typ)
			case "/issues/X-1/links":
				fmt.Fprint(w, "[]")
			default:
				t.Error(r.URL)
			}
		})
		res, err := c.read(false, []string{"X-1"})
		rec := res.Records["X-1"]
		if err != nil || rec.Task["importance"] != "bad" || rec.Mine != tc.mine || rec.State != tc.state || rec.Task["status"] != "onHold" {
			t.Error(tc, rec, err)
		}
	}
}

func TestStatusCache(t *testing.T) {
	pages := 0
	card := "null"
	last := "3"
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/myself":
			fmt.Fprint(w, `{"login":"alex"}`)
		case "/issues/X-1", "/issues/X-2", "/issues/X-3":
			name := map[string]string{"/issues/X-1": "later", "/issues/X-2": "missing", "/issues/X-3": "first"}[r.URL.Path]
			fmt.Fprintf(w, `{"key":%q,"summary":"private","version":1,"status":{"key":%q},"statusType":%s}`, r.URL.Path[8:], name, card)
		case "/statuses":
			pages++
			w.Header().Set("X-Total-Pages", "3")
			switch r.URL.Query().Get("page") {
			case "1":
				fmt.Fprint(w, `[{"key":"first","type":"new"}]`)
			case "2":
				fmt.Fprint(w, `[{"key":"later","type":"paused"}]`)
			case "3":
				w.Header().Set("X-Total-Pages", last)
				fmt.Fprint(w, `[{"key":"last","type":"done"}]`)
			default:
				t.Error(r.URL)
			}
		default:
			fmt.Fprint(w, "[]")
		}
	})
	check := func(key, state string, count int) {
		t.Helper()
		res, err := c.read(false, []string{key})
		if err != nil || res.Records[key].State != state || pages != count {
			t.Fatal(res.Records, err, pages)
		}
		for _, secret := range []string{"private", "alex", "secret", c.base, "org"} {
			if strings.Contains(string(res.Cache), secret) {
				t.Fatal("private cache")
			}
		}
		c.cache = res.Cache
	}
	check("X-1", "paused", 2)
	check("X-3", "open", 2)
	check("X-2", "unknown", 5)
	check("X-2", "unknown", 5)
	var cache statusCache
	if err := json.Unmarshal(c.cache, &cache); err != nil {
		t.Fatal(err)
	}
	cache.Missing["missing"] = time.Now().Add(-25 * time.Hour)
	c.cache, _ = json.Marshal(cache)
	check("X-2", "unknown", 8)
	card = `{"key":"inProgress"}`
	check("X-2", "in_progress", 8)
	check("X-1", "in_progress", 8)
	card = "null"
	check("X-2", "in_progress", 8)
	c.refresh = true
	last = "2"
	if res, err := c.read(false, []string{"X-1"}); err == nil || !res.Partial || res.Cache != nil {
		t.Fatal(err, res)
	}
	last = "3"
	check("X-1", "paused", 14)
	c.refresh = false
	c.cache = []byte("bad")
	check("X-1", "paused", 16)
}

func TestCacheScope(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { t.Error("unexpected request") })
	d := c.directory()
	d.Types["ready"] = "new"
	c.cache, _ = json.Marshal(d)
	for _, key := range []string{"organization", "cloud", "root"} {
		other := *c
		other.params = module.Task{"organization": "org"}
		switch key {
		case "organization":
			other.params["organization"] = "different"
		case "cloud":
			other.params["cloud"] = true
		case "root":
			other.base += "/v3"
		}
		if len(other.directory().Types) > 0 {
			t.Error(key)
		}
	}
}

func TestAmbiguousPatch(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) })
	res, err := c.write(module.Request{Task: module.Task{"key": "X-1"}, Changes: module.Task{"title": "new"}, Version: "1"}, true)
	if err == nil || res.Rejected {
		t.Fatal(err, res)
	}
}

func TestPullUntypedStatuses(t *testing.T) {
	pages := 0
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/myself":
			fmt.Fprint(w, "{}")
		case "/issues/_search":
			w.Header().Set("X-Total-Pages", "1")
			fmt.Fprint(w, `[
   {"key":"X-1","version":1,"summary":"deploy","status":{"key":"production"},"statusType":{}},
   {"key":"X-2","version":1,"summary":"wait","status":{"key":"onHold"},"statusType":{}},
   {"key":"X-3","version":1,"summary":"work","status":{"key":"active"},"statusType":{"key":"new"}}
   ]`)
		case "/issues/X-1/links", "/issues/X-2/links", "/issues/X-3/links":
			fmt.Fprint(w, "[]")
		case "/statuses":
			pages++
			w.Header().Set("X-Total-Pages", "2")
			w.Header().Set("X-Total-Count", "3")
			if r.URL.Query().Get("page") == "1" {
				fmt.Fprint(w, `[{"id":16,"key":"production"},{"key":"active","type":"done"}]`)
			} else {
				fmt.Fprint(w, `[{"key":"onHold","type":"paused"}]`)
			}
		default:
			t.Error(r.URL)
		}
	})
	for _, step := range []struct {
		refresh bool
		pages   int
	}{{false, 2}, {false, 2}, {true, 4}} {
		c.refresh = step.refresh
		res, err := c.read(true, nil)
		if err != nil || res.Partial || pages != step.pages {
			t.Fatal(step, err, pages)
		}
		if a := res.Records["X-1"]; a.State != "unknown" || a.Task["status"] != "production" || a.CompletedAt != "" || res.Records["X-2"].State != "paused" || res.Records["X-3"].State != "open" {
			t.Fatal(res.Records)
		}
		c.cache = res.Cache
	}
}

func TestInvalidStatusRefresh(t *testing.T) {
	for _, tc := range []struct{ name, second, total string }{
		{"empty key", `[{"key":"","type":"new"}]`, "2"},
		{"duplicate", `[{"key":"production","type":"done"}]`, "2"},
		{"missing page", `[]`, "1"},
		{"wrong total", `[{"key":"other","type":"new"}]`, "3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/myself" {
					fmt.Fprint(w, "{}")
					return
				}
				w.Header().Set("X-Total-Pages", "2")
				w.Header().Set("X-Total-Count", tc.total)
				if r.URL.Query().Get("page") == "1" {
					fmt.Fprint(w, `[{"key":"production"}]`)
					return
				}
				fmt.Fprint(w, tc.second)
			})
			c.refresh = true
			if res, err := c.read(false, nil); err == nil || !res.Partial || res.Cache != nil {
				t.Fatal(res, err)
			}
		})
	}
}

func TestProjectStatus(t *testing.T) {
	for raw, want := range map[string]any{`"active"`: "active", `{"key":"planned","id":4}`: "planned", `{"id":"done"}`: "done", `{"id":7}`: "7", `null`: nil, `{"display":"Unknown"}`: nil} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.Method + " " + r.URL.Path {
			case "GET /myself":
				fmt.Fprint(w, "{}")
			case "GET /projects/4":
				fmt.Fprintf(w, `{"id":4,"name":"test","status":%s,"importance":12}`, raw)
			default:
				t.Error(r.Method, r.URL)
			}
		})
		res, err := c.read(false, []string{"project:4"})
		task := res.Records["project:4"].Task
		if err != nil || task["status"] != want || task["importance"] != 12.0 {
			t.Error(raw, task, err)
		}
	}
}

func TestSecondaryReadback(t *testing.T) {
	for _, after := range []string{`{"primary":{"id":3},"secondary":[{"id":5}]}`, `{"secondary":[{"id":5}]}`, `null`, `{"primary":null}`} {
		project := "null"
		before, want := module.ProjectRoles(0, nil), module.ProjectRoles(0, []int{5})
		if after == `{"primary":null}` {
			project = `{"primary":null,"secondary":[{"id":5}]}`
			before, want = want, before
		}
		writes := 0
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.Method + " " + r.URL.Path {
			case "GET /v3/issues/X-1":
				fmt.Fprintf(w, `{"key":"X-1","version":1,"summary":"test","project":%s}`, project)
			case "GET /v3/issues/X-1/links":
				fmt.Fprint(w, "[]")
			case "PATCH /v3/issues/X-1":
				writes++
				project = after
				fmt.Fprint(w, `{"key":"X-1"}`)
			default:
				t.Error(r.Method, r.URL)
			}
		})
		c.base += "/v3"
		req := module.Request{Task: module.Task{"key": "X-1"}, Version: "1", Before: module.Task{"projects": before}, Changes: module.Task{"projects": want}}
		if res, err := c.write(req, true); writes != 1 || err == nil || res.Rejected || !strings.Contains(err.Error(), "project") {
			t.Error(after, res, err)
		}
	}
}

func TestProjectFailure(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /myself":
			fmt.Fprint(w, "{}")
		case "GET /projects/4":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "GET /fields/importance":
			fmt.Fprint(w, `{"id":"importance"}`)
		default:
			t.Error(r.Method, r.URL)
		}
	})
	if res, err := c.read(false, []string{"project:4"}); err == nil || !res.Partial {
		t.Error(res, err)
	}
	req := module.Request{Task: module.Task{"key": "project:4"}, Version: "1", Changes: module.Task{"importance": 20}}
	if _, err := c.write(req, true); err == nil {
		t.Error("accepted a project importance write")
	}
}

func TestDemoteConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		version     int
		fail        bool
	}{
		{"confirmed", `{"key":"TEST-38"}`, 14, false},
		{"empty response", "", 14, false},
		{"missing key", `{}`, 14, false},
		{"lost response", "disconnect", 14, false},
		{"unchanged version", `{"key":"TEST-38"}`, 13, true},
		{"older version", `{"key":"TEST-38"}`, 9, true},
		{"lost and unconfirmed", "disconnect", 13, true},
		{"wrong key", `{"key":"TEST-39"}`, 14, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writes, reads := 0, 0
			c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.Method + " " + r.URL.Path {
				case "GET /v3/issues/TEST-38":
					reads++
					if writes == 0 {
						fmt.Fprint(w, `{"key":"TEST-38","summary":"test","version":13,"project":{"primary":{"id":"570766"},"secondary":[]}}`)
					} else {
						fmt.Fprintf(w, `{"key":"TEST-38","summary":"test","version":%d,"project":{"primary":null,"secondary":[{"id":"570766"}]}}`, tc.version)
					}
				case "GET /v3/issues/TEST-38/links":
					fmt.Fprint(w, "[]")
				case "PATCH /v3/issues/TEST-38":
					writes++
					var raw json.RawMessage
					if json.NewDecoder(r.Body).Decode(&raw) != nil || string(raw) != `{"project":{"primary":null,"secondary":[570766]}}` || r.URL.RawQuery != "version=13" {
						t.Error(r.URL, string(raw))
					}
					if tc.reply == "disconnect" {
						panic(http.ErrAbortHandler)
					}
					fmt.Fprint(w, tc.reply)
				default:
					t.Error(r.URL)
				}
			})
			c.base += "/v3"
			req := module.Request{Task: module.Task{"key": "TEST-38"}, Version: "13", Before: module.Task{"projects": module.ProjectRoles(570766, nil)}, Changes: module.Task{"projects": module.ProjectRoles(0, []int{570766})}}
			res, err := c.write(req, true)
			if (err != nil) != tc.fail || writes != 1 || reads != 2 || res.Rejected || !tc.fail && res.Key != "TEST-38" {
				t.Fatal(res, err, writes, reads)
			}
		})
	}
}

func TestDemoteLimit(t *testing.T) {
	c := testClient(t, func(_ http.ResponseWriter, r *http.Request) { t.Error("unexpected request", r.URL) })
	c.base += "/v3"
	ids := make([]int, 40)
	for i := range ids {
		ids[i] = i + 1
	}
	req := module.Request{Task: module.Task{"key": "TEST-1"}, Version: "1", Before: module.Task{"projects": module.ProjectRoles(40, ids[:39])}, Changes: module.Task{"projects": module.ProjectRoles(0, ids)}}
	if res, err := c.write(req, true); err == nil || !res.Rejected || !strings.Contains(err.Error(), "39") {
		t.Fatal(res, err)
	}
}

func TestDemotePartialLinks(t *testing.T) {
	for name, value := range map[string]string{"X-Total-Pages": "2", "X-Total-Count": "1"} {
		c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.Method + " " + r.URL.Path {
			case "GET /v3/issues/X-1":
				fmt.Fprint(w, `{"key":"X-1","version":1,"summary":"test","project":{"primary":{"id":10},"secondary":[]}}`)
			case "GET /v3/issues/X-1/links":
				w.Header().Set(name, value)
				fmt.Fprint(w, "[]")
			default:
				t.Error(r.Method, r.URL)
			}
		})
		c.base += "/v3"
		req := module.Request{Task: module.Task{"key": "X-1"}, Version: "1", Before: module.Task{"projects": module.ProjectRoles(10, nil)}, Changes: module.Task{"projects": module.ProjectRoles(0, []int{10})}}
		if _, err := c.write(req, false); err == nil {
			t.Errorf("accepted incomplete links with %s", name)
		}
	}
}
