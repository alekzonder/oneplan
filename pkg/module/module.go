// Package module implements the JSON protocol for oneplan task providers.
package module

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

const ProtocolVersion = 3

type Task map[string]any

// Order describes external importance. Independent writes leave every other record unchanged.
type Order struct {
	Min         int  `json:"min"`
	Max         int  `json:"max"`
	Descending  bool `json:"descending"`
	Independent bool `json:"independent"`
}

type Description struct {
	Order        *Order            `json:"order,omitempty"`
	Name         string            `json:"name"`
	Protocol     int               `json:"protocol"`
	ParamsSchema json.RawMessage   `json:"params_schema"`
	Fields       map[string]string `json:"fields"`
	Capabilities []string          `json:"capabilities"`
}
type Request struct {
	Cache        json.RawMessage   `json:"cache,omitempty"`
	RefreshCache bool              `json:"refresh_cache,omitempty"`
	Params       map[string]any    `json:"params"`
	Keys         []string          `json:"keys,omitempty"`
	Task         Task              `json:"task,omitempty"`
	Changes      Task              `json:"changes,omitempty"`
	Before       Task              `json:"before,omitempty"`
	Version      string            `json:"version,omitempty"`
	Create       bool              `json:"create,omitempty"`
	Links        map[string]string `json:"links,omitempty"`
}
type Record struct {
	CompletedAt string            `json:"completed_at,omitempty"`
	Task        Task              `json:"task"`
	Version     string            `json:"version"`
	Links       map[string]string `json:"links,omitempty"`
	Selected    bool              `json:"selected"`
	Descendant  bool              `json:"descendant,omitempty"`
	State       string            `json:"state"`
	Mine        bool              `json:"mine"`
	Children    []string          `json:"children,omitempty"`
}

// ErrRejected indicates a definitive refusal before any write.
var ErrRejected = errors.New("operation rejected")

type Response struct {
	Rejected bool              `json:"rejected,omitempty"`
	Cache    json.RawMessage   `json:"cache,omitempty"`
	Records  map[string]Record `json:"records"`
	Key      string            `json:"key,omitempty"`
	Missing  map[string]string `json:"missing,omitempty"`
	Partial  bool              `json:"partial,omitempty"`
	Error    string            `json:"error,omitempty"`
}

func Text(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func Strings(v any) []string {
	if a, ok := v.([]string); ok {
		return a
	}
	a, _ := v.([]any)
	out := make([]string, 0, len(a))
	for _, item := range a {
		out = append(out, Text(item))
	}
	return out
}

type Handler func(string, Request) (Response, error)

func Run(d Description, h Handler, args []string, in io.Reader, out io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("expected one module operation")
	}
	enc := json.NewEncoder(out)
	switch args[0] {
	case "describe":
		d.Protocol = ProtocolVersion
		return enc.Encode(d)
	case "pull", "get", "validate", "push":
		var r Request
		dec := json.NewDecoder(in)
		if dec.Decode(&r) != nil || dec.Decode(new(any)) != io.EOF {
			return fmt.Errorf("invalid request")
		}
		res, err := h(args[0], r)
		if err != nil {
			res.Error = err.Error()
		}
		return enc.Encode(res)
	default:
		return fmt.Errorf("unknown operation")
	}
}
func Main(d Description, h Handler) {
	if err := Run(d, h, os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
