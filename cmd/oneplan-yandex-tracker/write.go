package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/alekzonder/oneplan/pkg/module"
)

var issueKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[0-9]+$`)
var queueKey = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

type field struct {
	ID       string
	Readonly bool
	Schema   struct{ Required bool }
}

func (c *client) checkCreate(r module.Request, body module.Task) error {
	q := module.Text(r.Task["queue"])
	if q == "" {
		q = module.Text(c.params["queue"])
	}
	if !queueKey.MatchString(q) || strings.TrimSpace(module.Text(body["summary"])) == "" || module.Text(r.Task["key"]) != "" {
		return fmt.Errorf("create requires queue, title and no existing key")
	}
	body["queue"] = q
	var fields []field
	if _, err := c.do("GET", "/queues/"+q+"/fields", nil, &fields); err != nil {
		return fmt.Errorf("queue %s: %w", q, err)
	}
	if fields == nil {
		return fmt.Errorf("missing queue metadata")
	}
	for _, f := range fields {
		if f.Schema.Required && !f.Readonly && module.Text(body[f.ID]) == "" {
			return fmt.Errorf("queue requires field %s", f.ID)
		}
	}
	if _, ok := r.Task["projects"]; ok {
		return fmt.Errorf("edit projects after publication")
	}
	return c.checkRefs("", module.Strings(r.Task["depends_on"]))
}

func (c *client) checkRefs(key string, refs []string) error {
	for _, k := range refs {
		if !issueKey.MatchString(k) || key == k {
			return fmt.Errorf("invalid reference %q", k)
		}
		var i issue
		if err := c.getIssue(k, &i); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		if i.Key != k || i.Version == "" {
			return fmt.Errorf("unverified reference %s", k)
		}
	}
	return nil
}

func (c *client) fields(r module.Request) (module.Task, error) {
	body := module.Task{}
	for k, v := range r.Changes {
		if description.Fields[k] != "bidirectional" {
			return nil, fmt.Errorf("cannot write %s", k)
		}
		switch k {
		case "depends_on", "projects":
			continue
		case "title":
			if s, ok := v.(string); !ok || strings.TrimSpace(s) == "" {
				return nil, fmt.Errorf("missing title")
			}
			k = "summary"
		case "type":
			s, ok := v.(string)
			if !ok || s == "" {
				return nil, fmt.Errorf("invalid type")
			}
			v = module.Task{"key": s}
		case "importance":
			var f field
			if _, err := c.do("GET", "/fields/importance", nil, &f); err != nil {
				return nil, fmt.Errorf("importance unavailable: %w", err)
			}
			if f.ID != "importance" || f.Readonly {
				return nil, fmt.Errorf("importance unavailable")
			}
			if v != nil {
				n, err := strconv.Atoi(module.Text(v))
				if err != nil || n < description.Order.Min || n > description.Order.Max {
					return nil, fmt.Errorf("invalid importance")
				}
				v = n
			}
		case "parent":
			if module.Text(v) == "" {
				v = nil
			} else if err := c.checkRefs(module.Text(r.Task["key"]), []string{module.Text(v)}); err != nil {
				return nil, err
			}
		case "description":
			if _, ok := v.(string); !ok && v != nil {
				return nil, fmt.Errorf("invalid description")
			}
		}
		body[k] = v
	}
	return body, nil
}

func (c *client) write(r module.Request, push bool) (res module.Response, err error) {
	body, err := c.fields(r)
	if err != nil {
		return res, err
	}
	key := module.Text(r.Task["key"])
	path, method := "/issues", "POST"
	if r.Create {
		if err = c.checkCreate(r, body); err != nil {
			return res, err
		}
	} else {
		v, e := strconv.Atoi(r.Version)
		if !issueKey.MatchString(key) || e != nil || v < 1 {
			return res, fmt.Errorf("valid issue key and version required")
		}
		path, method = fmt.Sprintf("/issues/%s?version=%d", key, v), "PATCH"
	}
	if roles, ok := r.Changes["projects"]; ok {
		if r.Create || !strings.HasSuffix(c.base, "/v3") {
			res.Rejected = true
			return res, fmt.Errorf("project changes require a published issue and Tracker API v3")
		}
		if err := c.projectChange(r, key, roles, body); err != nil {
			res.Rejected = errors.Is(err, module.ErrRejected)
			return res, err
		}
	}
	if deps, ok := r.Changes["depends_on"]; ok {
		if r.Create || len(body) > 0 {
			return res, fmt.Errorf("write dependencies separately")
		}
		return res, c.changeLinks(key, r, deps, push)
	}
	if !push || len(body) == 0 {
		return res, nil
	}
	var saved ref
	_, err = c.do(method, path, body, &saved)
	if body["project"] != nil {
		return c.confirmProjectWrite(r, key, saved.Key, len(body) == 1, err)
	}
	if err != nil {
		return res, err
	}
	if !issueKey.MatchString(saved.Key) || !r.Create && saved.Key != key {
		return res, fmt.Errorf("unconfirmed issue key")
	}
	res.Key = saved.Key
	return res, nil
}

// A lost PATCH response can be recovered by key only for a project-only edit.
func (c *client) confirmProjectWrite(r module.Request, key, saved string, onlyProjects bool, writeErr error) (module.Response, error) {
	var res module.Response
	if code, ok := errors.AsType[apiError](writeErr); ok && code < 500 {
		res.Rejected = rejectedProject(writeErr)
		return res, writeErr
	}
	current, err := c.membership(key)
	if err != nil {
		return res, fmt.Errorf("verify projects: %w", err)
	}
	if saved != "" && saved != key {
		return res, fmt.Errorf("unconfirmed issue key")
	}
	before, _ := strconv.Atoi(r.Version)
	after, err := strconv.Atoi(current.Version)
	if err != nil || after <= before || !sameProjects(current.Task["projects"], r.Changes["projects"]) {
		return res, errors.Join(writeErr, fmt.Errorf("unconfirmed project membership or version"))
	}
	if !onlyProjects && (writeErr != nil || saved == "") {
		return res, errors.Join(writeErr, fmt.Errorf("projects verified but other changes unconfirmed"))
	}
	res.Key = key
	return res, nil
}

func (c *client) changeLinks(k string, r module.Request, deps any, push bool) error {
	switch deps.(type) {
	case []any, []string:
	default:
		return fmt.Errorf("expected a list of dependencies")
	}
	next := module.Strings(deps)
	if err := c.checkRefs(k, next); err != nil {
		return err
	}
	rec, err := c.record(k, issue{}, ref{}, nil)
	if err != nil {
		return err
	}
	if rec.Version != r.Version || !maps.Equal(rec.Links, r.Links) {
		return fmt.Errorf("stale version or link IDs")
	}
	if !push {
		return nil
	}
	path := "/issues/" + k + "/links"
	keep := map[string]bool{}
	for _, dep := range next {
		if rec.Links[dep] == "" && !keep[dep] {
			body := module.Task{"relationship": "depends on", "issue": dep}
			if _, err := c.do("POST", path, body, nil); err != nil {
				return err
			}
		}
		keep[dep] = true
	}
	if err := c.links(k, &rec); err != nil {
		return err
	}
	for _, dep := range next {
		if rec.Links[dep] == "" {
			return fmt.Errorf("unconfirmed dependency %s", dep)
		}
	}
	for dep, id := range r.Links {
		if keep[dep] {
			continue
		}
		if rec.Links[dep] != id {
			return fmt.Errorf("changed link ID for %s", dep)
		}
		if _, err := c.do("DELETE", path+"/"+id, nil, nil); err != nil {
			return err
		}
	}
	if err := c.links(k, &rec); err != nil {
		return err
	}
	for dep := range r.Links {
		if !keep[dep] && rec.Links[dep] != "" {
			return fmt.Errorf("unconfirmed removal %s", dep)
		}
	}
	return nil
}

func sameProjects(a, b any) bool {
	p, s, err := module.ParseProjects(a)
	q, t, other := module.ParseProjects(b)
	return err == nil && other == nil && p == q && slices.Equal(s, t)
}

// A partial project object is enough for display but cannot verify a replacement set.
func (c *client) membership(key string) (module.Record, error) {
	cards := map[string]issue{}
	current, err := c.record(key, issue{}, ref{}, cards)
	if err != nil {
		return current, err
	}
	var roles *struct{ Secondary []json.RawMessage }
	if json.Unmarshal(cards[key].Project, &roles) != nil || roles != nil && roles.Secondary == nil {
		return current, fmt.Errorf("project membership unavailable or incomplete")
	}
	return current, nil
}

func (c *client) projectChange(r module.Request, key string, roles any, body module.Task) error {
	primary, secondary, err := module.ParseProjects(roles)
	if err != nil {
		return err
	}
	if len(secondary) >= 40 {
		return fmt.Errorf("%w: at most 39 secondary projects", module.ErrRejected)
	}
	current, err := c.membership(key)
	if err != nil {
		return err
	}
	actual := current.Task["projects"]
	if current.Version != r.Version || !sameProjects(actual, r.Before["projects"]) {
		return fmt.Errorf("project membership or version changed")
	}
	if sameProjects(actual, roles) {
		return nil
	}
	patch := module.Task{}
	previous, others := module.Projects(actual)
	if !slices.Equal(others, secondary) {
		patch["secondary"] = secondary
	}
	if primary != previous {
		if len(current.Children) > 0 {
			return fmt.Errorf("%w: changing primary project may also change child issues", module.ErrRejected)
		}
		if primary == 0 {
			if c.params["cloud"] == true {
				return fmt.Errorf("%w: primary demotion is unverified for cloud organizations", module.ErrRejected)
			}
			if !sameProjects(roles, module.ProjectRoles(0, append(others, previous))) {
				return fmt.Errorf("%w: can only move the primary project to secondary while preserving all other memberships", module.ErrRejected)
			}
			patch["primary"] = nil
		} else {
			patch["primary"] = primary
		}
	}
	body["project"] = patch
	return nil
}

func rejectedProject(err error) bool {
	code, ok := errors.AsType[apiError](err)
	return ok && (code == 400 || code == 403 || code == 422)
}
