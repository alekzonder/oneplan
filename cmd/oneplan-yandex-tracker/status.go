package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/alekzonder/oneplan/pkg/module"
)

var states = map[string]string{"new": "open", "inProgress": "in_progress", "paused": "paused", "done": "closed"}

type statusCache struct {
	Scope   string
	Types   map[string]string
	Missing map[string]time.Time
}

func (c *client) directory() statusCache {
	identity := fmt.Sprintf("v1\x00%s\x00%t\x00%s", c.base, c.params["cloud"] == true, module.Text(c.params["organization"]))
	scope := fmt.Sprintf("%x", sha256.Sum256([]byte(identity)))
	var d statusCache
	if c.refresh || json.Unmarshal(c.cache, &d) != nil || d.Scope != scope || d.Types == nil || d.Missing == nil {
		return statusCache{scope, map[string]string{}, map[string]time.Time{}}
	}
	for key, miss := range d.Missing {
		if time.Since(miss) >= 24*time.Hour || miss.After(time.Now()) {
			delete(d.Missing, key)
		}
	}
	return d
}

func (i issue) cardType() string {
	if i.StatusType == nil || (i.StatusType.Key == "" && i.StatusType.ID == nil) {
		return ""
	}
	if states[i.StatusType.Key] != "" {
		return i.StatusType.Key
	}
	if id, ok := i.StatusType.ID.(string); ok && states[id] != "" {
		return id
	}
	return "unknown"
}

func (c *client) resolve(res *module.Response, cards map[string]issue) error {
	d := c.directory()
	needed := map[string]bool{}
	evidence := map[string]string{}
	for _, i := range cards {
		key := i.Status.Key
		if key == "" {
			continue
		}
		if typ := i.cardType(); typ != "" {
			if typ != "unknown" {
				evidence[key] = typ
			}
		} else if d.Types[key] == "" && d.Missing[key].IsZero() {
			needed[key] = true
		}
	}
	for k := range evidence {
		delete(needed, k)
	}
	if len(needed) > 0 || c.refresh {
		if err := c.statuses(d, needed); err != nil {
			return err
		}
	}
	for k, typ := range evidence {
		d.Types[k] = typ
		delete(d.Missing, k)
	}
	for k, i := range cards {
		typ := i.cardType()
		if typ == "" {
			typ = d.Types[i.Status.Key]
		}
		rec := res.Records[k]
		applyState(&rec, i, states[typ])
		res.Records[k] = rec
	}
	var err error
	res.Cache, err = json.Marshal(d)
	return err
}

func (c *client) statuses(d statusCache, needed map[string]bool) error {
	pages, total := 1, -1
	seen := map[string]bool{}
	for page := 1; page <= pages; page++ {
		var batch []status
		h, err := c.do("GET", "/statuses?page="+strconv.Itoa(page), nil, &batch)
		if err != nil {
			return err
		}
		count := h.Get("X-Total-Pages")
		pages, total, err = statusPage(count, h.Get("X-Total-Count"), page, pages, total, batch)
		if err != nil {
			return err
		}
		for _, s := range batch {
			if s.Key == "" || seen[s.Key] {
				return fmt.Errorf("invalid or duplicate status")
			}
			seen[s.Key] = true
			if s.Type == "" {
				continue
			}
			d.Types[s.Key] = s.Type
			delete(d.Missing, s.Key)
			delete(needed, s.Key)
		}
		if total >= 0 && (len(seen) > total || page == pages && len(seen) != total) {
			return fmt.Errorf("incomplete status count")
		}
		if count == "" {
			if c.refresh {
				return fmt.Errorf("missing status page count")
			}
			return nil
		}
		if !c.refresh && len(needed) == 0 {
			return nil
		}
	}
	for key := range needed {
		d.Missing[key] = time.Now()
	}
	return nil
}

type status struct{ Key, Type string }

func statusPage(count, items string, page, pages, total int, batch []status) (int, int, error) {
	if count != "" || page > 1 {
		n, err := strconv.Atoi(count)
		if err != nil || n < 0 || page > 1 && n != pages {
			return 0, 0, fmt.Errorf("invalid status page count on page %d", page)
		}
		pages = n
	}
	if batch == nil || pages == 0 && len(batch) > 0 || pages > 1 && len(batch) == 0 {
		return 0, 0, fmt.Errorf("incomplete status page %d", page)
	}
	if v := items; v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || total >= 0 && total != n {
			return 0, 0, fmt.Errorf("unstable status count")
		}
		total = n
	}
	return pages, total, nil
}
