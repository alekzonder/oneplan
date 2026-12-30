package workspace

import (
	"github.com/alekzonder/oneplan/pkg/module"
	"testing"
)

type cacheFixture struct {
	req module.Request
	out module.Response
}

func (f *cacheFixture) Call(_ string, r module.Request) (module.Response, error) {
	f.req = r
	return f.out, nil
}

func TestModuleCache(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	w := openStorage(t)
	f := &cacheFixture{}
	d := module.Description{Name: "fixture"}
	if _, err := w.cached(f, d, true); err == nil {
		t.Fatal("unsupported refresh")
	}
	c, err := w.cached(f, d, false)
	if err != nil || c != f {
		t.Fatal(err)
	}
	d.Capabilities = []string{"cache"}
	const path = ".oneplan/cache/modules/fixture.json"
	putFile(t, path, "{")
	call := func(refresh bool) {
		t.Helper()
		c, err := w.cached(f, d, refresh)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = c.Call("pull", module.Request{}); err != nil {
			t.Fatal(err)
		}
	}
	f.out = module.Response{Records: map[string]Record{}, Cache: []byte(`{"k":1}`)}
	call(false)
	if f.req.Cache != nil {
		t.Fatal("corrupt cache passed through")
	}
	expectFile(t, path, `{"k":1}`)
	f.out.Partial = true
	f.out.Cache = []byte(`{"k":2}`)
	call(true)
	if !f.req.RefreshCache || string(f.req.Cache) != `{"k":1}` {
		t.Fatal(f.req)
	}
	expectFile(t, path, `{"k":1}`)
	f.out.Partial = false
	call(false)
	expectFile(t, path, `{"k":2}`)
}
