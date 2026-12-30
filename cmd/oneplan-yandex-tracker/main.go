package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/alekzonder/oneplan/pkg/module"
)

var description = module.Description{
	Order: &module.Order{Min: 0, Max: 110, Descending: true, Independent: true},
	Name:  "yandex-tracker", Capabilities: []string{"pull", "get", "validate", "push"},
	ParamsSchema: json.RawMessage(`{
 "type":"object","additionalProperties":false,
 "required":["token","organization","queries"],
 "properties":{
 "token":{"type":"string","minLength":1},
 "organization":{"type":"string","minLength":1},
 "cloud":{"type":"boolean"},
 "queue":{"type":"string","pattern":"^[A-Z][A-Z0-9_]*$"},
 "queries":{"type":"array","minItems":1,"items":{"type":"string","minLength":1}}
 }}`),
	Fields: map[string]string{
		"title": "bidirectional", "description": "bidirectional", "type": "bidirectional", "importance": "bidirectional", "parent": "bidirectional", "depends_on": "bidirectional",
		"priority": "pull", "assignee": "pull", "status": "pull", "projects": "pull", "planning_status": "local",
	},
}

type client struct {
	base   string
	http   *http.Client
	params module.Task
}

func main() {
	module.Main(description, func(op string, r module.Request) (module.Response, error) {
		c := client{base: "https://api.tracker.yandex.net/v3", params: r.Params, http: &http.Client{
			Timeout:       20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}}
		if op == "pull" || op == "get" {
			return c.read(op == "pull", r.Keys)
		}
		return c.write(r, op == "push")
	})
}

type apiError int

func (e apiError) Error() string {
	return fmt.Sprintf("tracker HTTP %d %s", e, http.StatusText(int(e)))
}

func (c *client) do(method, path string, body, out any) (http.Header, error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequest(method, c.base+path, &buf)
	if err != nil {
		return nil, err
	}
	org := "X-Org-ID"
	if c.params["cloud"] == true {
		org = "X-Cloud-Org-ID"
	}
	req.Header.Set(org, module.Text(c.params["organization"]))
	req.Header.Set("Authorization", "OAuth "+module.Text(c.params["token"]))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Language", "en")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, apiError(resp.StatusCode)
	}
	if out != nil {
		dec := json.NewDecoder(resp.Body)
		if dec.Decode(out) != nil || dec.Decode(new(any)) != io.EOF {
			return nil, fmt.Errorf("invalid tracker response for %s", path)
		}
	}
	return resp.Header, nil
}
