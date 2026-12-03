package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/algebananazzzzz/odyssey/internal/render"
	"github.com/algebananazzzzz/odyssey/internal/types"
	"github.com/algebananazzzzz/odyssey/internal/validate"
)

func manifest(t *testing.T) *types.Manifest {
	t.Helper()
	m, err := validate.Manifest(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestInferFromStack(t *testing.T) {
	a := render.Answers{Stack: "nextjs"}
	if err := Infer(manifest(t), &a); err != nil {
		t.Fatal(err)
	}
	if a.Architecture != "cloudflare-worker" || a.Provider != "cloudflare" {
		t.Fatalf("inferred %q/%q", a.Architecture, a.Provider)
	}
}

func TestInferUnknownProvider(t *testing.T) {
	a := render.Answers{Provider: "bogus"}
	if err := Infer(manifest(t), &a); err == nil {
		t.Fatal("unknown provider accepted")
	}
}

func TestInferConflict(t *testing.T) {
	a := render.Answers{Stack: "nextjs", Provider: "aws"}
	if err := Infer(manifest(t), &a); err == nil {
		t.Fatal("conflicting provider accepted")
	}
}

func TestInferLeavesAmbiguity(t *testing.T) {
	m := manifest(t)
	m.Stacks["nextjs"] = types.Spec{Architectures: []types.Architecture{"cloudflare-worker", "aws-ecs"}}
	a := render.Answers{Stack: "nextjs"}
	if err := Infer(m, &a); err != nil {
		t.Fatal(err)
	}
	if a.Architecture != "" {
		t.Fatalf("ambiguous architecture guessed: %q", a.Architecture)
	}
}

func TestParseVars(t *testing.T) {
	vars, err := ParseVars([]string{"CUSTOM_DOMAIN=x.com", "prd:CUSTOM_DOMAIN=y.com"}, []string{"preprod", "prd"})
	if err != nil {
		t.Fatal(err)
	}
	if vars["preprod"]["CUSTOM_DOMAIN"] != "x.com" || vars["prd"]["CUSTOM_DOMAIN"] != "y.com" {
		t.Fatalf("vars = %v", vars)
	}
	if _, err := ParseVars([]string{"staging:X=1"}, []string{"prd"}); err == nil {
		t.Fatal("unknown env accepted")
	}
	if _, err := ParseVars([]string{"lower=1"}, []string{"prd"}); err == nil {
		t.Fatal("bad name accepted")
	}
}

func TestReport(t *testing.T) {
	m := manifest(t)
	a := render.Answers{Stack: "nextjs", Project: "acme-web"}
	if err := Infer(m, &a); err != nil {
		t.Fatal(err)
	}
	missing := Missing(m, []string{"dual", "single"}, a)
	asks := []render.Ask{
		{Name: "CUSTOM_DOMAIN", Optional: true, PerEnv: true},
	}
	out := Report(a, map[string]bool{"architecture": true, "provider": true}, missing, asks)
	for _, want := range []string{
		"stack         nextjs",
		"architecture  cloudflare-worker   (derived)",
		"provider      cloudflare          (derived)",
		"--environments",
		"dual | single",
		"optional (empty ok)",
		"per-env: --var prd:CUSTOM_DOMAIN=",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("report missing %q:\n%s", want, out)
		}
	}
}

func TestValidProject(t *testing.T) {
	if err := ValidProject("Bad Name"); err == nil {
		t.Fatal("bad project code accepted")
	}
	if err := ValidProject("acme-web2"); err != nil {
		t.Fatalf("good project code rejected: %v", err)
	}
}

func TestMissingFiltersStacksByProvider(t *testing.T) {
	missing := Missing(manifest(t), []string{"dual", "single"}, render.Answers{Provider: "aws"})
	for _, c := range missing {
		if c.Flag != "--stack" {
			continue
		}
		want := []string{"astro", "go-lambda", "go-service", "node-lambda", "node-puppeteer"}
		if strings.Join(c.Options, " ") != strings.Join(want, " ") {
			t.Fatalf("--stack options = %v, want %v", c.Options, want)
		}
		return
	}
	t.Fatal("no --stack choice in missing")
}

// withGitOnly adds a providerless architecture that nextjs can also target.
func withGitOnly(t *testing.T) *types.Manifest {
	t.Helper()
	m := manifest(t)
	m.Architectures["git-only"] = types.Spec{}
	spec := m.Stacks["nextjs"]
	spec.Architectures = append(spec.Architectures, "git-only")
	m.Stacks["nextjs"] = spec
	return m
}

func TestInferProviderless(t *testing.T) {
	a := render.Answers{Architecture: "git-only"}
	if err := Infer(withGitOnly(t), &a); err != nil {
		t.Fatal(err)
	}
	if a.Provider != "" {
		t.Fatalf("provider = %q, want none", a.Provider)
	}
}

func TestMissingProviderless(t *testing.T) {
	m := withGitOnly(t)
	a := render.Answers{Architecture: "git-only"}
	if err := Infer(m, &a); err != nil {
		t.Fatal(err)
	}
	for _, c := range Missing(m, []string{"dual"}, a) {
		if c.Flag == "--provider" {
			t.Fatalf("provider still asked for a providerless architecture: %v", c)
		}
	}
}

func TestReportProviderNone(t *testing.T) {
	out := Report(render.Answers{Architecture: "git-only", Stack: "nextjs"}, nil, nil, nil)
	if !strings.Contains(out, "provider      none") {
		t.Fatalf("report:\n%s", out)
	}
}
