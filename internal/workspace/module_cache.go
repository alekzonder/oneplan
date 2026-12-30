package workspace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/alekzonder/oneplan/pkg/module"
)

type cachedCaller struct {
	Caller
	workspace *Workspace
	path      string
	data      json.RawMessage
	refresh   bool
}

// The provider validates the module name before returning its description.
func (w *Workspace) cached(c Caller, d module.Description, refresh bool) (Caller, error) {
	if !slices.Contains(d.Capabilities, "cache") {
		if refresh {
			return nil, fmt.Errorf("module %s does not support --refresh-cache", d.Name)
		}
		return c, nil
	}
	dir := cacheDir + "/modules"
	if err := ensureDir(w.root, dir); err != nil {
		return nil, err
	}
	cc := &cachedCaller{Caller: c, workspace: w, path: dir + "/" + d.Name + ".json", refresh: refresh}
	if info, err := w.root.Lstat(cc.path); err == nil && info.Mode().IsRegular() {
		if data, err := w.root.ReadFile(cc.path); err == nil && json.Valid(data) {
			cc.data = data
		}
	}
	return cc, nil
}

func (c *cachedCaller) Call(op string, r module.Request) (module.Response, error) {
	r.Cache = c.data
	r.RefreshCache = c.refresh && op == "pull"
	out, err := c.Caller.Call(op, r)
	if err != nil || out.Partial || out.Error != "" || (op != "pull" && op != "get") || (op == "pull" && out.Records == nil) {
		return out, err
	}
	if len(out.Cache) > 0 && !bytes.Equal(c.data, out.Cache) {
		if err := c.workspace.write(c.path, out.Cache, false); err != nil {
			return out, err
		}
		c.data = out.Cache
	}
	return out, nil
}
