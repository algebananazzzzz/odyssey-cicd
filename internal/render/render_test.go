package render

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/algebananazzzzz/odyssey/internal/types"
	"github.com/algebananazzzzz/odyssey/internal/validate"
)

var templates = os.DirFS("../..")

func answers() Answers {
	return Answers{
		Provider: "cloudflare", Architecture: "cloudflare-worker",
		Stack: "nextjs", Environments: "dual", Project: "acme-web", Dir: "./acme-web",
		Vars: map[string]map[string]string{
			"preprod": {"CUSTOM_DOMAIN": "pre.example.com"},
			"prd":     {"CUSTOM_DOMAIN": "example.com"},
		},
	}
}

func testBuild(t *testing.T, a Answers) *Plan {
	t.Helper()
	m, err := validate.Manifest(templates)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Build(templates, m, a)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func file(t *testing.T, p *Plan, path string) File {
	t.Helper()
	for _, f := range p.Files {
		if f.Path == path {
			return f
		}
	}
	t.Fatalf("plan has no %s; have %v", path, paths(p))
	return File{}
}

func paths(p *Plan) []string {
	var out []string
	for _, f := range p.Files {
		out = append(out, f.Path)
	}
	return out
}

func TestShapesAndEnvs(t *testing.T) {
	shapes, err := Shapes(templates)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"dual", "single"}; !equal(shapes, want) {
		t.Fatalf("shapes = %v, want %v", shapes, want)
	}
	p := testBuild(t, answers())
	if want := []string{"preprod", "prd"}; !equal(p.Envs, want) {
		t.Fatalf("envs = %v, want %v", p.Envs, want)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestWorkflowsRendered(t *testing.T) {
	p := testBuild(t, answers())
	for _, path := range []string{
		".github/workflows/1-ci-branch.yml",
		".github/workflows/2-ci-merge.yml",
		".github/workflows/3-deploy-preprod.yml",
		".github/workflows/4-deploy-prd.yml",
		".github/scripts/semver-tag.sh",
		".github/scripts/promote-tag.sh",
	} {
		f := file(t, p, path)
		if f.Unit != "workflows" {
			t.Fatalf("%s unit = %q, want workflows", path, f.Unit)
		}
	}
	merge := file(t, p, ".github/workflows/2-ci-merge.yml").Body
	if strings.Contains(merge, "# >>>") || strings.Contains(merge, "# <<<") {
		t.Fatalf("marker lines survived in 2-ci-merge.yml")
	}
	if !strings.Contains(merge, "infra-check") {
		t.Fatalf("ci infra marker body not injected:\n%s", merge)
	}
	pre := file(t, p, ".github/workflows/3-deploy-preprod.yml").Body
	if !strings.Contains(pre, `name: "preprod"`) {
		t.Fatalf("PREPROD_ENV not substituted in preprod deploy")
	}
	if strings.Contains(pre, "{{") && !strings.Contains(pre, "${{") {
		t.Fatalf("unsubstituted odyssey token in preprod deploy")
	}
	if !strings.Contains(pre, "${{") {
		t.Fatalf("github expressions must survive substitution")
	}
	if f := file(t, p, ".github/scripts/semver-tag.sh"); f.Mode != 0o755 {
		t.Fatalf("script mode = %o, want 755", f.Mode)
	}
}

func TestNoProviderDeletesInfraMarkers(t *testing.T) {
	a := answers()
	a.Provider = ""
	p := testBuild(t, a)
	merge := file(t, p, ".github/workflows/2-ci-merge.yml").Body
	if strings.Contains(merge, "infra-check") || strings.Contains(merge, "# >>>") {
		t.Fatalf("no-provider render kept infra content:\n%s", merge)
	}
}

// overlay copies the real templates into memory and adds extra fragment files,
// so a test can exercise engine features before any real fragment uses them.
func overlay(t *testing.T, extra map[string]string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	err := fs.WalkDir(templates, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != "." && d.IsDir() && path != "fragments" && !strings.HasPrefix(path, "fragments/") {
			return fs.SkipDir
		}
		if d.IsDir() || (path != "manifest.yml" && !strings.HasPrefix(path, "fragments/")) {
			return nil
		}
		data, err := fs.ReadFile(templates, path)
		if err != nil {
			return err
		}
		out[path] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for path, body := range extra {
		out[path] = &fstest.MapFile{Data: []byte(body)}
	}
	return out
}

func buildFrom(t *testing.T, fsys fs.FS, m *types.Manifest, a Answers) *Plan {
	t.Helper()
	p, err := Build(fsys, m, a)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func awsAnswers() Answers {
	return Answers{Provider: "aws", Architecture: "aws-ecs", Stack: "go-service", Environments: "dual", Project: "acme-web", Dir: "./acme-web"}
}

// job returns one top-level job's block from a rendered workflow.
func job(t *testing.T, workflow, name string) string {
	t.Helper()
	start := strings.Index(workflow, "\n  "+name+":\n")
	if start == -1 {
		t.Fatalf("no job %q in:\n%s", name, workflow)
	}
	rest := workflow[start+1:]
	if end := regexp.MustCompile(`\n  [a-z][a-z-]*:\n`).FindStringIndex(rest[1:]); end != nil {
		return rest[:end[0]+1]
	}
	return rest
}

func TestDefaultRunners(t *testing.T) {
	p := testBuild(t, answers())
	for _, path := range []string{".github/workflows/3-deploy-preprod.yml", ".github/workflows/4-deploy-prd.yml"} {
		deploy := job(t, file(t, p, path).Body, "deploy")
		for _, want := range []string{`runner: ${{ fromJSON('["ubuntu-latest"]') }}`, "runs-on: ${{ matrix.runner }}", "max-parallel: 1", `contents: "read"`} {
			if !strings.Contains(deploy, want) {
				t.Fatalf("%s deploy job missing %q:\n%s", path, want, deploy)
			}
		}
	}
	if prd := file(t, p, ".github/workflows/4-deploy-prd.yml").Body; !strings.Contains(prd, "make deploy ENV=prd") {
		t.Fatalf("default deploy step lost:\n%s", prd)
	}
}

func TestRunnersAndReleaseFromArchitecture(t *testing.T) {
	fsys := overlay(t, map[string]string{
		"fragments/makefile/deploy/cloudflare-worker/workflows/deploy.yml": "      - name: custom\n        run: make deploy ENV={{ENV}} CUSTOM=1\n",
	})
	m, err := validate.Manifest(fsys)
	if err != nil {
		t.Fatal(err)
	}
	spec := m.Architectures["cloudflare-worker"]
	spec.Runners = []string{"ubuntu-latest", "macos-latest"}
	spec.Release = true
	m.Architectures["cloudflare-worker"] = spec
	p := buildFrom(t, fsys, m, answers())
	prd := file(t, p, ".github/workflows/4-deploy-prd.yml").Body
	deploy := job(t, prd, "deploy")
	for _, want := range []string{`["ubuntu-latest", "macos-latest"]`, `contents: "write"`, "make deploy ENV=prd CUSTOM=1"} {
		if !strings.Contains(deploy, want) {
			t.Fatalf("prd deploy job missing %q:\n%s", want, deploy)
		}
	}
	if strings.Contains(prd, "name: 🚀 Deploy\n") {
		t.Fatalf("default deploy step survived the hook:\n%s", prd)
	}
	if pre := file(t, p, ".github/workflows/3-deploy-preprod.yml").Body; !strings.Contains(pre, "ENV=preprod CUSTOM=1") {
		t.Fatalf("preprod hook body not env-substituted:\n%s", pre)
	}
	for _, path := range paths(p) {
		if strings.HasSuffix(path, "/workflows/deploy.yml") && !strings.HasPrefix(path, ".github/") {
			t.Fatalf("hook file copied into project: %s", path)
		}
	}
}
