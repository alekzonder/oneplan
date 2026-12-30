package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alekzonder/oneplan/pkg/module"
)

type ref struct {
	Key, ID, CloudUID string
	TrackerUID        json.Number
}
type issue struct {
	Key, Summary, Description, ResolvedAt string
	Resolution                            ref
	Version                               json.Number
	Status, Type, Priority, Parent        ref
	Assignee                              *ref
	Importance                            *float64
	Project                               struct {
		Primary   ref
		Secondary []ref
	}
}

func (c *client) search(query string, found map[string]issue) error {
	pages, total := 1, -1
	seen := map[string]bool{}
	for page := 1; page <= pages; page++ {
		var batch []issue
		path := fmt.Sprintf("/issues/_search?page=%d", page)
		if size := c.params["page_size"]; size != nil {
			path += "&perPage=" + module.Text(size)
		}
		h, err := c.do("POST", path, module.Task{"query": query}, &batch)
		if err != nil {
			return err
		}
		n, err := strconv.Atoi(h.Get("X-Total-Pages"))
		if err != nil || n < 0 || (page > 1 && n != pages) {
			return fmt.Errorf("invalid page count on page %d", page)
		}
		if batch == nil || (n == 0 && len(batch) > 0) || (len(batch) == 0 && n > 1) {
			return fmt.Errorf("incomplete search page %d", page)
		}
		pages = n
		if v := h.Get("X-Total-Count"); v != "" {
			num, err := strconv.Atoi(v)
			if err != nil || num < 0 || total >= 0 && total != num {
				return fmt.Errorf("unstable search count")
			}
			total = num
		}
		for _, i := range batch {
			if i.Key == "" || seen[i.Key] {
				return fmt.Errorf("missing or duplicate issue key")
			}
			found[i.Key] = i
			seen[i.Key] = true
		}
	}
	if (total >= 0 && len(seen) != total) || len(seen) >= 10000 {
		return fmt.Errorf("incomplete search or paging limit reached, narrow the query")
	}
	return nil
}

func (c *client) read(pull bool, keys []string) (res module.Response, err error) {
	res.Records = map[string]module.Record{}
	res.Missing = map[string]string{}
	defer func() { res.Partial = err != nil }()
	var me ref
	if _, err = c.do("GET", "/myself", nil, &me); err != nil {
		return res, err
	}
	var statuses []struct{ Key, Type string }
	if _, err = c.do("GET", "/statuses", nil, &statuses); err != nil {
		return res, err
	}
	states := map[string]string{}
	for _, s := range statuses {
		states[s.Key] = map[string]string{"new": "open", "inProgress": "in_progress", "done": "closed"}[s.Type]
	}
	found := map[string]issue{}
	if pull {
		for _, q := range module.Strings(c.params["queries"]) {
			if err = c.search(q, found); err != nil {
				return res, err
			}
		}
		for k := range found {
			keys = append(keys, k)
		}
	}
	for len(keys) > 0 {
		k := keys[0]
		keys = keys[1:]
		if k == "" || res.Missing[k] != "" || res.Records[k].Task != nil {
			continue
		}
		rec, e := c.record(k, found[k], me, states)
		switch {
		case errors.Is(e, apiError(403)):
			res.Missing[k] = "forbidden"
		case errors.Is(e, apiError(404)):
			res.Missing[k] = "not found"
		case e == nil:
			res.Records[k] = rec
			if pull {
				keys = append(keys, module.Text(rec.Task["parent"]))
				keys = append(keys, module.Strings(rec.Task["projects"])...)
				keys = append(keys, module.Strings(rec.Task["depends_on"])...)
				if rec.Selected {
					keys = append(keys, rec.Children...)
				}
			}
		default:
			return res, fmt.Errorf("%s: %w", k, e)
		}
	}
	return res, nil
}

func (c *client) record(k string, i issue, me ref, states map[string]string) (module.Record, error) {
	r := module.Record{Selected: i.Key != "", State: "unknown"}
	if id, ok := strings.CutPrefix(k, "project:"); ok {
		var p struct {
			ID, Name   string
			Importance *float64
			Version    json.Number
		}
		if _, err := c.do("GET", "/projects/"+url.PathEscape(id), nil, &p); err != nil {
			return r, err
		}
		if id == "" || p.ID != id {
			return r, fmt.Errorf("unexpected project ID")
		}
		r.Task = module.Task{"key": k, "type": "project", "title": p.Name}
		if p.Importance != nil {
			r.Task["importance"] = *p.Importance
		}
		r.Version = p.Version.String()
		return r, nil
	}
	if !r.Selected {
		if _, err := c.do("GET", "/issues/"+url.PathEscape(k), nil, &i); err != nil {
			return r, err
		}
	}
	if i.Key != k || i.Summary == "" || i.Version == "" {
		return r, fmt.Errorf("incomplete or renamed issue")
	}
	r.Version = i.Version.String()
	if state := states[i.Status.Key]; state != "" {
		r.State = state
		if state == "closed" {
			switch strings.ToLower(i.Resolution.Key) {
			case "cancelled", "canceled", "wontfix", "duplicate", "invalid":
				r.State = "cancelled"
			}
			for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05-0700"} {
				if t, err := time.Parse(layout, i.ResolvedAt); err == nil {
					r.CompletedAt = t.UTC().Format(time.RFC3339Nano)
					break
				}
			}
		}
	}
	r.Task = module.Task{"key": k, "title": i.Summary, "description": i.Description, "type": i.Type.Key, "priority": i.Priority.Key, "status": i.Status.Key}
	if i.Importance != nil {
		r.Task["importance"] = *i.Importance
	}
	if a := i.Assignee; a != nil {
		if a.ID == "" {
			return r, fmt.Errorf("missing assignee ID")
		}
		r.Task["assignee"] = a.ID
		r.Mine = a.ID == me.TrackerUID.String() || a.CloudUID != "" && a.CloudUID == me.CloudUID
	}
	if i.Parent.Key != "" {
		r.Task["parent"] = i.Parent.Key
	}
	projects := []string{}
	for _, p := range append([]ref{i.Project.Primary}, i.Project.Secondary...) {
		if p.ID != "" {
			projects = append(projects, "project:"+p.ID)
		}
	}
	r.Task["projects"] = projects
	err := c.links(k, &r)
	return r, err
}

func (c *client) links(k string, r *module.Record) error {
	var links []struct {
		ID        json.Number
		Type      struct{ ID, Inward, Outward string }
		Direction string
		Object    ref
	}
	if _, err := c.do("GET", "/issues/"+url.PathEscape(k)+"/links", nil, &links); err != nil {
		return err
	}
	if links == nil {
		return fmt.Errorf("missing links")
	}
	deps := []string{}
	r.Links = map[string]string{}
	for _, l := range links {
		other := l.Object.Key
		if other == "" || l.Type.ID == "" {
			return fmt.Errorf("incomplete link")
		}
		kind := l.Type.ID
		if isDependency(l.Type.Outward) || isDependency(l.Type.Inward) {
			kind = "dependent"
		}
		switch kind {
		case "subtask":
			switch l.Direction {
			case "outward":
				r.Children = append(r.Children, other)
			case "inward":
				r.Task["parent"] = other
			default:
				return fmt.Errorf("unknown subtask direction")
			}
		case "dependent", "depends", "depend":
			if l.Direction != "inward" && l.Direction != "outward" {
				return fmt.Errorf("unknown dependency direction")
			}
			inward := l.Direction == "inward"
			if isDependency(l.Type.Outward) {
				inward = !inward
			}
			if inward {
				if l.ID == "" || r.Links[other] != "" {
					return fmt.Errorf("ambiguous dependency")
				}
				r.Links[other] = l.ID.String()
				deps = append(deps, other)
			}
		}
	}
	slices.Sort(deps)
	r.Task["depends_on"] = deps
	return nil
}

func isDependency(label string) bool {
	return strings.EqualFold(label, "depends on") || strings.EqualFold(label, "зависит от")
}
