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
	Key, ID, CloudUID, Login string
	TrackerUID               json.Number
}
type issue struct {
	Key, Summary, Description, ResolvedAt string
	StatusStartTime                       string
	Resolution                            ref
	Version                               json.Number
	Status, Type, Priority, Parent        ref
	Assignee                              *ref
	StatusType                            *struct {
		Key string
		ID  any
	}
	Importance any
	Project    json.RawMessage
}

// Without an explicit projection Tracker can omit even an empty project.
const issueFields = "project,summary,description,type,priority,assignee,status,statusType,statusStartTime,resolution,resolvedAt,importance,parent"

func (c *client) getIssue(key string, dst *issue) error {
	_, err := c.do("GET", "/issues/"+url.PathEscape(key)+"?fields="+issueFields, nil, dst)
	return err
}

func (c *client) search(query string, found map[string]issue) error {
	pages, total := 1, -1
	seen := map[string]bool{}
	for page := 1; page <= pages; page++ {
		var batch []issue
		path := fmt.Sprintf("/issues/_search?page=%d&fields=%s", page, issueFields)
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
	cards := map[string]issue{}
	if err = c.expand(&res, keys, found, me, cards, pull); err != nil {
		return res, err
	}
	return res, c.resolve(&res, cards)
}

func (c *client) expand(res *module.Response, keys []string, found map[string]issue, me ref, cards map[string]issue, pull bool) error {
	descendants := map[string]bool{}
	for len(keys) > 0 {
		k := keys[0]
		keys = keys[1:]
		if k == "" || res.Missing[k] != "" {
			continue
		}
		rec, loaded := res.Records[k]
		if loaded {
			if rec.Selected || rec.Descendant || !descendants[k] {
				continue
			}
		} else {
			var err error
			rec, err = c.record(k, found[k], me, cards)
			switch {
			case errors.Is(err, apiError(403)):
				res.Missing[k] = "forbidden"
				continue
			case errors.Is(err, apiError(404)):
				res.Missing[k] = "not found"
				continue
			case err != nil:
				return fmt.Errorf("%s: %w", k, err)
			}
			if pull {
				keys = append(keys, module.Text(rec.Task["parent"]))
				keys = append(keys, module.Strings(rec.Task["depends_on"])...)
				p, s := module.Projects(rec.Task["projects"])
				for _, id := range append(s, p) {
					if id > 0 {
						keys = append(keys, fmt.Sprintf("project:%d", id))
					}
				}
			}
		}
		rec.Descendant = !rec.Selected && descendants[k]
		res.Records[k] = rec
		if pull && (rec.Selected || rec.Descendant) {
			for _, child := range rec.Children {
				descendants[child] = true
				keys = append(keys, child)
			}
		}
	}
	return nil
}

type projectRef struct {
	ID      json.RawMessage
	ShortID json.Number
}

func (p projectRef) number() (int, error) {
	if p.ShortID == "" && json.Unmarshal(p.ID, &p.ShortID) != nil {
		return 0, fmt.Errorf("invalid project ID")
	}
	n, err := strconv.Atoi(p.ShortID.String())
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid project shortId")
	}
	return n, nil
}

func readProjects(data json.RawMessage) (map[string]any, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("invalid project data")
	}
	for name := range fields {
		if name != "primary" && name != "secondary" {
			return nil, fmt.Errorf("unknown project format")
		}
	}
	var primary int
	if raw := fields["primary"]; raw != nil && string(raw) != "null" {
		var p projectRef
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, fmt.Errorf("invalid primary project")
		}
		var err error
		primary, err = p.number()
		if err != nil {
			return nil, err
		}
	}
	var refs []projectRef
	if raw := fields["secondary"]; raw != nil && json.Unmarshal(raw, &refs) != nil {
		return nil, fmt.Errorf("invalid secondary projects")
	}
	var secondary []int
	for _, p := range refs {
		id, err := p.number()
		if err != nil {
			return nil, err
		}
		secondary = append(secondary, id)
	}
	if fields != nil && fields["primary"] == nil {
		return nil, fmt.Errorf("missing primary project")
	}
	return module.ProjectRoles(primary, secondary), nil
}

func projectStatus(value any) string {
	if fields, ok := value.(map[string]any); ok {
		if key, _ := fields["key"].(string); key != "" {
			return key
		}
		value = fields["id"]
	}
	switch value.(type) {
	case string, float64:
		return module.Text(value)
	}
	return ""
}

func (c *client) record(k string, i issue, me ref, cards map[string]issue) (module.Record, error) {
	r := module.Record{Selected: i.Key != "", State: "unknown"}
	if id, ok := strings.CutPrefix(k, "project:"); ok {
		var p struct {
			projectRef
			Name       string
			Status     any
			Importance any
			Version    json.Number
		}
		if _, err := c.do("GET", "/projects/"+url.PathEscape(id), nil, &p); err != nil {
			return r, err
		}
		if n, err := p.number(); err != nil || strconv.Itoa(n) != id {
			return r, fmt.Errorf("unexpected project ID")
		}
		r.Task = module.Task{"key": k, "type": "project", "title": p.Name}
		if status := projectStatus(p.Status); status != "" {
			r.Task["status"] = status
		}
		if p.Importance != nil {
			r.Task["importance"] = p.Importance
		}
		r.Version = p.Version.String()
		return r, nil
	}
	if !r.Selected {
		if err := c.getIssue(k, &i); err != nil {
			return r, err
		}
	}
	if i.Key != k || i.Summary == "" || i.Version == "" {
		return r, fmt.Errorf("incomplete or renamed issue")
	}
	r.Version = i.Version.String()
	r.Task = module.Task{"key": k, "title": i.Summary, "description": i.Description, "type": i.Type.Key, "priority": i.Priority.Key, "status": i.Status.Key}
	if started, ok := trackerTime(i.StatusStartTime); ok {
		r.Task["status_start_time"] = started.Format(time.RFC3339Nano)
	}
	if i.Importance != nil {
		r.Task["importance"] = i.Importance
	}
	if a := i.Assignee; a != nil {
		if a.ID == "" {
			return r, fmt.Errorf("missing assignee ID")
		}
		r.Task["assignee"] = a.ID
		r.Mine = a.ID == me.Login || a.ID == me.TrackerUID.String() || a.CloudUID != "" && a.CloudUID == me.CloudUID
	}
	if i.Parent.Key != "" {
		r.Task["parent"] = i.Parent.Key
	}
	if i.Project != nil {
		roles, err := readProjects(i.Project)
		if err != nil {
			return r, err
		}
		r.Task["projects"] = roles
	}
	err := c.links(k, &r)
	if err == nil && cards != nil {
		cards[k] = i
	}
	return r, err
}

func (c *client) links(k string, r *module.Record) error {
	var links []struct {
		ID        json.Number
		Type      struct{ ID, Inward, Outward string }
		Direction string
		Object    ref
	}
	h, err := c.do("GET", "/issues/"+url.PathEscape(k)+"/links", nil, &links)
	if err != nil {
		return err
	}
	pages, count := h.Get("X-Total-Pages"), h.Get("X-Total-Count")
	singlePage := pages == "" || pages == "1" || pages == "0" && len(links) == 0
	if links == nil || !singlePage || count != "" && count != strconv.Itoa(len(links)) {
		return fmt.Errorf("missing or incomplete links")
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

func applyState(r *module.Record, i issue, state string) {
	if state == "" {
		return
	}
	r.State = state
	if state != "closed" {
		return
	}
	switch strings.ToLower(i.Resolution.Key) {
	case "cancelled", "canceled", "wontfix", "duplicate", "invalid":
		r.State = "cancelled"
	}
	if t, ok := trackerTime(i.ResolvedAt); ok {
		r.CompletedAt = t.UTC().Format(time.RFC3339Nano)
	}
}

func trackerTime(value string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05-0700"} {
		if t, err := time.Parse(layout, value); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
