//go:build combos

package render

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/algebananazzzzz/odyssey/internal/types"
	"github.com/algebananazzzzz/odyssey/internal/utils"
	"github.com/algebananazzzzz/odyssey/internal/validate"
)

// TestCombos renders every stack x architecture x shape and runs the checks a
// generated project's own CI would, so a fragment that only breaks in one
// combination still fails here. Opt-in: needs terraform, actionlint and network.
func TestCombos(t *testing.T) {
	for _, tool := range []string{"terraform", "actionlint", "make", "bash"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Fatalf("%s not on PATH", tool)
		}
	}
	m, err := validate.Manifest(templates)
	if err != nil {
		t.Fatal(err)
	}
	shapes, err := Shapes(templates)
	if err != nil {
		t.Fatal(err)
	}
	for _, stack := range utils.Sorted(m.Stacks) {
		for _, arch := range m.Stacks[stack].Architectures {
			for _, shape := range shapes {
				t.Run(string(stack)+"/"+string(arch)+"/"+shape, func(t *testing.T) {
					checkCombo(t, m, stack, arch, shape)
				})
			}
		}
	}
}

func checkCombo(t *testing.T, m *types.Manifest, stack types.Stack, arch types.Architecture, shape string) {
	a := Answers{
		Provider: string(m.Architectures[arch].Provider), Architecture: string(arch),
		Stack: string(stack), Environments: shape, Project: "acme-web",
	}
	scan := testBuild(t, a)
	a.Vars = map[string]map[string]string{}
	for _, env := range scan.Envs {
		a.Vars[env] = map[string]string{}
		for _, ask := range Asks(m, scan) {
			if !ask.Optional {
				a.Vars[env][ask.Name] = "required-value"
			} else {
				a.Vars[env][ask.Name] = ""
			}
		}
	}
	dir := t.TempDir()
	if err := testBuild(t, a).Apply(dir, nil); err != nil {
		t.Fatal(err)
	}
	run(t, dir, "make", "help")
	scripts, _ := filepath.Glob(filepath.Join(dir, "scripts", "*.sh"))
	ghScripts, _ := filepath.Glob(filepath.Join(dir, ".github", "scripts", "*.sh"))
	for _, s := range append(scripts, ghScripts...) {
		run(t, dir, "bash", "-n", s)
	}
	workflows, _ := filepath.Glob(filepath.Join(dir, ".github", "workflows", "*.yml"))
	run(t, dir, "actionlint", append([]string{"-shellcheck=", "-pyflakes="}, workflows...)...)
	if _, err := os.Stat(filepath.Join(dir, "infra")); err == nil {
		run(t, dir, "terraform", "-chdir=infra", "fmt", "-check", "-recursive")
		run(t, dir, "terraform", "-chdir=infra", "init", "-backend=false", "-input=false")
		run(t, dir, "terraform", "-chdir=infra", "validate")
	}
}

func run(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TF_PLUGIN_CACHE_DIR="+pluginCache(t))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
}

// pluginCache shares provider downloads across combinations.
func pluginCache(t *testing.T) string {
	dir := filepath.Join(os.TempDir(), "odyssey-combos-plugins")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}
