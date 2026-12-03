package cli

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/algebananazzzzz/odyssey/internal/render"
)

// Next tells the person how to finish setup: make init does the one-time
// local steps and configures what GitHub needs before the first deploy.
func Next(p *render.Plan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "next: cd %s && make init\n", p.Dir)
	if names := append(append([]string{}, p.Github.Variables...), p.Github.Secrets...); len(names) > 0 {
		fmt.Fprintf(&b, "      configures github: %s\n", strings.Join(names, " "))
	}
	return b.String()
}

func RunInit(dir string) error {
	cmd := exec.Command("make", "init")
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("make init: %w", err)
	}
	return nil
}
