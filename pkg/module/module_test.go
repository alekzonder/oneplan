package module

import (
	"io"
	"strings"
	"testing"
)

func TestInvalid(t *testing.T) {
	for _, input := range []string{"{", "{} {}"} {
		if Run(Description{}, nil, []string{"push"}, strings.NewReader(input), io.Discard) == nil {
			t.Fatal(input)
		}
	}
}
