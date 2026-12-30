// Package provider discovers a trusted executable and validates its contract.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/alekzonder/oneplan/internal/schema"
	"github.com/alekzonder/oneplan/pkg/module"
	"gopkg.in/yaml.v3"
)

type Client struct {
	path   string
	params map[string]any
	Desc   module.Description
}

var nameRE = regexp.MustCompile("^[a-z0-9][a-z0-9-]*$")
var envRE = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

func Open(data []byte) (*Client, error) {
	var cfg struct {
		Module string
		Params map[string]any
	}
	if yaml.Unmarshal(data, &cfg) != nil || !nameRE.MatchString(cfg.Module) {
		return nil, errors.New("invalid oneplan.yaml")
	}
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	name := "oneplan-" + cfg.Module
	c := &Client{path: filepath.Join(dir, name), params: cfg.Params}
	if _, err = os.Stat(c.path); os.IsNotExist(err) {
		c.path, err = exec.LookPath(name)
		if err != nil {
			return nil, err
		}
	}
	if err = c.invoke(context.Background(), "describe", module.Request{}, &c.Desc); err != nil {
		return nil, err
	}
	if c.Desc.Protocol != module.ProtocolVersion {
		return nil, fmt.Errorf("module %s uses protocol %d, oneplan requires %d. Update the module or check ONEPLAN_MODULES_DIR", c.path, c.Desc.Protocol, module.ProtocolVersion)
	}
	if c.Desc.Name != cfg.Module || len(c.Desc.Fields) == 0 {
		return nil, errors.New("incompatible module description")
	}
	if o := c.Desc.Order; o != nil && (o.Min > o.Max || c.Desc.Fields["importance"] == "") {
		return nil, errors.New("invalid importance scale")
	}
	for _, mode := range c.Desc.Fields {
		switch mode {
		case "pull", "push", "local", "bidirectional":
		default:
			return nil, errors.New("invalid module field mode")
		}
	}
	s, err := schema.Compile(c.Desc.ParamsSchema)
	if err != nil {
		return nil, err
	}
	for key, v := range c.params {
		if str, ok := v.(string); ok {
			c.params[key] = envRE.ReplaceAllStringFunc(str, func(m string) string {
				value := os.Getenv(m[2 : len(m)-1])
				if value == "" {
					err = fmt.Errorf("missing environment variable %s", m)
				}
				return value
			})
		}
	}
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(c.params)
	if err != nil {
		return nil, errors.New("invalid module params")
	}
	if err = s.Validate(raw); err != nil {
		return nil, err
	}
	return c, nil
}
func (c *Client) invoke(parent context.Context, op string, r module.Request, out any) error {
	ctx, cancel := context.WithTimeout(parent, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.path, op)
	cmd.WaitDelay = time.Second
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	cmd.Stdin = bytes.NewReader(data)
	b, err := cmd.Output()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("module %s: %w", op, err)
	}
	if json.Unmarshal(b, out) != nil {
		return fmt.Errorf("module %s: invalid JSON", op)
	}
	return nil
}
func (c *Client) Call(op string, r module.Request) (module.Response, error) {
	r.Params = c.params
	var out module.Response
	if err := c.invoke(context.Background(), op, r, &out); err != nil {
		return out, err
	}
	if out.Error != "" {
		msg := out.Error
		for _, v := range c.params {
			if s, ok := v.(string); ok && len(s) > 2 {
				msg = strings.ReplaceAll(msg, s, "[redacted]")
			}
		}
		if out.Rejected && !out.Partial && (op == "push" || op == "validate") {
			return out, fmt.Errorf("%w: %s", module.ErrRejected, msg)
		}
		return out, errors.New(msg)
	}
	if out.Partial {
		return out, errors.New("incomplete response")
	}
	if op == "pull" || op == "get" {
		return out, validateRecords(out, r.Keys)
	}
	return out, nil
}

func validateRecords(out module.Response, keys []string) error {
	if out.Records == nil && len(out.Missing) == 0 {
		return errors.New("empty module response")
	}
	for _, k := range keys {
		if _, ok := out.Records[k]; !ok && out.Missing[k] == "" {
			return fmt.Errorf("incomplete module response for %s", k)
		}
	}
	for k, reason := range out.Missing {
		if _, ok := out.Records[k]; ok || k == "" || reason == "" {
			return errors.New("invalid missing record")
		}
	}
	for k, rec := range out.Records {
		if roles, ok := rec.Task["projects"]; ok {
			if _, _, err := module.ParseProjects(roles); err != nil {
				return err
			}
		}
		if rec.Task["type"] != "project" {
			_, body := rec.Task["description"].(string)
			if rec.Version == "" || module.Text(rec.Task["title"]) == "" || !body {
				return errors.New("incomplete module record")
			}
			if deps, ok := rec.Task["depends_on"]; ok {
				if _, valid := deps.([]any); !valid {
					return errors.New("invalid links")
				}
			}
		}
		if rec.Task["key"] != k || k == "" {
			return errors.New("invalid record key")
		}
	}
	return nil
}

func Dir() (string, error) {
	if d := os.Getenv("ONEPLAN_MODULES_DIR"); d != "" {
		return filepath.Abs(d)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "modules"), nil
}
func Describe(ctx context.Context, path string) (module.Description, error) {
	var d module.Description
	err := (&Client{path: path}).invoke(ctx, "describe", module.Request{}, &d)
	if err == nil && (d.Protocol != module.ProtocolVersion || !nameRE.MatchString(d.Name) || len(d.Fields) == 0) {
		err = errors.New("invalid or incompatible module description")
	}
	return d, err
}
