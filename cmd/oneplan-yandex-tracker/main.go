package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/alekzonder/oneplan/pkg/module"
)

var description = module.Description{
	Order: &module.Order{Min: 0, Max: 110, Descending: true, Independent: true},
	Name:  "yandex-tracker", Capabilities: []string{"pull", "get", "validate", "push", "cache"},
	ParamsSchema: json.RawMessage(`{
 "type":"object","additionalProperties":false,
 "required":["api_url","token","organization","queries"],
 "properties":{
 "api_url":{"type":"string","minLength":1},
 "timeout":{"type":"string","minLength":1},
 "page_size":{"type":"integer","minimum":1},
 "language":{"enum":["en","ru"]},
 "token":{"type":"string","minLength":1},
 "organization":{"type":"string","minLength":1},
 "cloud":{"type":"boolean"},
 "queue":{"type":"string","pattern":"^[A-Z][A-Z0-9_]*$"},
 "queries":{"type":"array","minItems":1,"items":{"type":"string","minLength":1}}
 }}`),
	Fields: map[string]string{
		"title": "bidirectional", "description": "bidirectional", "type": "bidirectional", "importance": "bidirectional", "parent": "bidirectional", "depends_on": "bidirectional",
		"priority": "pull", "assignee": "pull", "status": "pull", "projects": "bidirectional", "planning_status": "local",
	},
}

type client struct {
	base    string
	http    *http.Client
	params  module.Task
	cache   json.RawMessage
	refresh bool
}

func newClient(params module.Task) (*client, error) {
	raw, _ := params["api_url"].(string)
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#") {
		return nil, fmt.Errorf("params.api_url must be an absolute API URL without credentials, query or fragment")
	}
	localHTTP := u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
	if u.Scheme != "https" && !localHTTP {
		return nil, fmt.Errorf("params.api_url requires HTTPS except on loopback")
	}
	var timeout time.Duration
	if value, ok := params["timeout"]; ok {
		timeout, err = time.ParseDuration(module.Text(value))
		if err != nil || timeout <= 0 {
			return nil, fmt.Errorf("params.timeout must be a positive duration such as 20s")
		}
	}
	if value, ok := params["page_size"]; ok {
		n, err := strconv.Atoi(module.Text(value))
		if err != nil || n < 1 {
			return nil, fmt.Errorf("params.page_size must be a positive integer")
		}
	}
	return &client{base: strings.TrimRight(raw, "/"), params: params, http: &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func main() {
	module.Main(description, func(op string, r module.Request) (module.Response, error) {
		c, err := newClient(r.Params)
		if err != nil {
			return module.Response{}, err
		}
		if op == "pull" || op == "get" {
			c.cache, c.refresh = r.Cache, r.RefreshCache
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
	if lang := module.Text(c.params["language"]); lang != "" {
		req.Header.Set("Accept-Language", lang)
	}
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
