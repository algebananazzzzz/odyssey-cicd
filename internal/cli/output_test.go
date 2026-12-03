package cli

import (
	"strings"
	"testing"

	"github.com/algebananazzzzz/odyssey/internal/render"
	"github.com/algebananazzzzz/odyssey/internal/types"
)

func TestNext(t *testing.T) {
	p := &render.Plan{Dir: "./acme", Github: types.Github{Variables: []string{"STATE_BUCKET"}, Secrets: []string{"AWS_ROLE_ARN"}}}
	out := Next(p)
	for _, want := range []string{"cd ./acme && make init", "STATE_BUCKET", "AWS_ROLE_ARN"} {
		if !strings.Contains(out, want) {
			t.Fatalf("next missing %q:\n%s", want, out)
		}
	}
}
