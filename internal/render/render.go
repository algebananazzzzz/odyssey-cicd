package render

import (
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/algebananazzzzz/odyssey/internal/types"
)

// An odyssey token is {{UPPER}} not preceded by $ — "${{ }}" belongs to GitHub.
var tokenRe = regexp.MustCompile(`(\$?)\{\{([A-Z][A-Z0-9_]*)\}\}`)

type Answers struct {
	Provider     string
	Architecture string
	Stack        string
	Environments string
	Project      string
	Dir          string
	Vars         map[string]map[string]string
}

type File struct {
	Path   string
	Body   string
	Mode   fs.FileMode
	Unit   string
	PerEnv bool
}

type Plan struct {
	Dir     string
	Envs    []string
	Answers Answers
	Files   []File
	Github  types.Github
}

func Shapes(tfs fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(tfs, "fragments/workflows/deploy")
	if err != nil {
		return nil, err
	}
	var shapes []string
	for _, e := range entries {
		if e.IsDir() {
			shapes = append(shapes, e.Name())
		}
	}
	sort.Strings(shapes)
	return shapes, nil
}

func Envs(frag fs.FS, shape string) ([]string, error) {
	entries, err := fs.ReadDir(frag, "workflows/deploy/"+shape)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".yml") {
			seen[deployEnv(e.Name())] = true
		}
	}
	var envs []string
	for env := range seen {
		envs = append(envs, env)
	}
	sort.Slice(envs, func(i, j int) bool {
		if envs[i] == "preprod" {
			return true
		}
		if envs[j] == "preprod" {
			return false
		}
		return envs[i] < envs[j]
	})
	return envs, nil
}

func deployEnv(name string) string {
	if strings.Contains(name, "preprod") {
		return "preprod"
	}
	return "prd"
}

type renderer struct {
	frag   fs.FS
	envs   []string
	a      Answers
	arch   types.Spec
	github types.Github
	files  []File
}

func Build(tfs fs.FS, m *types.Manifest, a Answers) (*Plan, error) {
	frag, err := fs.Sub(tfs, "fragments")
	if err != nil {
		return nil, err
	}
	envs, err := Envs(frag, a.Environments)
	if err != nil {
		return nil, err
	}
	r := &renderer{frag: frag, envs: envs, a: a, arch: m.Architectures[types.Architecture(a.Architecture)], github: metadata(m, a)}
	if err := r.copyDir("workflows/scripts", ".github/scripts", "workflows"); err != nil {
		return nil, err
	}
	if err := r.workflows(); err != nil {
		return nil, err
	}
	if err := r.compose(m); err != nil {
		return nil, err
	}
	return &Plan{Dir: a.Dir, Envs: envs, Answers: a, Files: r.files, Github: r.github}, nil
}

func metadata(m *types.Manifest, a Answers) types.Github {
	var g types.Github
	for _, spec := range []types.Spec{
		m.Providers[types.Provider(a.Provider)],
		m.Architectures[types.Architecture(a.Architecture)],
		m.Stacks[types.Stack(a.Stack)],
	} {
		g.Variables = append(g.Variables, spec.Github.Variables...)
		g.Secrets = append(g.Secrets, spec.Github.Secrets...)
	}
	sort.Strings(g.Variables)
	sort.Strings(g.Secrets)
	return g
}

func (r *renderer) subst(text, env string) string {
	text = strings.ReplaceAll(text, "{{ENV_LIST}}", quotedList(r.envs))
	if env != "" {
		text = strings.ReplaceAll(text, "{{ENV}}", env)
	}
	lookup := env
	if lookup == "" {
		lookup = r.envs[0]
	}
	vars := r.a.Vars[lookup]
	runners := r.arch.Runners
	if len(runners) == 0 {
		runners = []string{"ubuntu-latest"}
	}
	contents := "read"
	if r.arch.Release {
		contents = "write"
	}
	engine := map[string]string{
		"PROJECT": r.a.Project, "PREPROD_ENV": "preprod", "PRD_ENV": "prd",
		"RUNNERS": quotedList(runners), "DEPLOY_CONTENTS": contents,
		"GITHUB_VARIABLES": strings.Join(r.github.Variables, " "),
		"GITHUB_SECRETS":   strings.Join(r.github.Secrets, " "),
		"ENVS":             strings.Join(r.envs, " "),
	}
	return tokenRe.ReplaceAllStringFunc(text, func(tok string) string {
		sub := tokenRe.FindStringSubmatch(tok)
		if sub[1] == "$" {
			return tok
		}
		if v, ok := engine[sub[2]]; ok {
			return v
		}
		if v, ok := vars[sub[2]]; ok {
			return v
		}
		return tok
	})
}

func quotedList(items []string) string {
	return `["` + strings.Join(items, `", "`) + `"]`
}

func (r *renderer) emit(path, body, unit, env string, perEnv bool) {
	mode := fs.FileMode(0o644)
	if strings.HasSuffix(path, ".sh") {
		mode = 0o755
	}
	r.files = append(r.files, File{Path: path, Body: r.subst(body, env), Mode: mode, Unit: unit, PerEnv: perEnv})
}

func (r *renderer) appendTo(path, body, unit, env string, perEnv bool) {
	for i, f := range r.files {
		if f.Path == path {
			r.files[i].Body = f.Body + "\n" + r.subst(body, env)
			return
		}
	}
	r.emit(path, body, unit, env, perEnv)
}

func (r *renderer) read(path string) (string, error) {
	data, err := fs.ReadFile(r.frag, path)
	return string(data), err
}

func (r *renderer) copyDir(src, dst, unit string) error {
	return fs.WalkDir(r.frag, src, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := r.read(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		// A .tmpl suffix keeps a fragment invisible to Go tooling and embed
		// (go.mod, *.go); the generated project gets the real name.
		rel = strings.TrimSuffix(rel, ".tmpl")
		r.emit(filepath.ToSlash(filepath.Join(dst, rel)), text, unit, "", false)
		return nil
	})
}

func markerRe(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?s)[ \t]*# >>> ` + name + `\n(.*?)[ \t]*# <<< ` + name + `\n`)
}

func fillMarker(text, name, body string, keep bool) string {
	re := markerRe(name)
	return re.ReplaceAllStringFunc(text, func(m string) string {
		if keep {
			return re.FindStringSubmatch(m)[1]
		}
		return body
	})
}

func (r *renderer) workflows() error {
	deployStep := ""
	hook := "makefile/deploy/" + r.a.Architecture + "/workflows/deploy.yml"
	if _, err := fs.Stat(r.frag, hook); err == nil {
		var rerr error
		if deployStep, rerr = r.read(hook); rerr != nil {
			return rerr
		}
	}
	ciInfra, deployInfra := "", ""
	if r.a.Provider != "" {
		var err error
		if ciInfra, err = r.read("workflows/ci/infra.yml"); err != nil {
			return err
		}
		if deployInfra, err = r.read("infra/providers/" + r.a.Provider + "/workflows/deploy.yml"); err != nil {
			return err
		}
	}
	for dir, infraBody := range map[string]string{
		"workflows/ci":                         ciInfra,
		"workflows/deploy/" + r.a.Environments: deployInfra,
	} {
		entries, err := fs.ReadDir(r.frag, dir)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".yml") || e.Name() == "infra.yml" {
				continue
			}
			text, err := r.read(dir + "/" + e.Name())
			if err != nil {
				return err
			}
			text = fillMarker(text, "infra", infraBody, false)
			text = fillMarker(text, "deploy", deployStep, deployStep == "")
			env := ""
			if strings.HasPrefix(dir, "workflows/deploy/") {
				env = deployEnv(e.Name())
			}
			r.emit(".github/workflows/"+e.Name(), text, "workflows", env, false)
		}
	}
	return nil
}
