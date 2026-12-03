package render

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/algebananazzzzz/odyssey/internal/types"
	"github.com/algebananazzzzz/odyssey/internal/validate"
)

func TestMakefileOrder(t *testing.T) {
	p := testBuild(t, answers())
	mk := file(t, p, "Makefile")
	if mk.Unit != "makefile" {
		t.Fatalf("Makefile unit = %q", mk.Unit)
	}
	iBase := strings.Index(mk.Body, ".DEFAULT_GOAL")
	iStack := strings.Index(mk.Body, "npm run build")
	iDeploy := strings.Index(mk.Body, "opennextjs-cloudflare")
	iInfra := strings.Index(mk.Body, "infra-init")
	if iBase == -1 || iStack == -1 || iDeploy == -1 || iInfra == -1 {
		t.Fatalf("missing sections: base=%d stack=%d deploy=%d infra=%d\n%s", iBase, iStack, iDeploy, iInfra, mk.Body)
	}
	if !(iBase < iStack && iStack < iDeploy && iDeploy < iInfra) {
		t.Fatalf("order wrong: base=%d stack=%d deploy=%d infra=%d", iBase, iStack, iDeploy, iInfra)
	}
	if strings.Contains(mk.Body, "{{PROJECT}}") {
		t.Fatalf("PROJECT not substituted in Makefile")
	}
}

func TestInfraPerEnv(t *testing.T) {
	p := testBuild(t, answers())
	for _, path := range []string{
		"infra/backend.tf", "infra/providers.tf", "infra/variables.tf", "infra/.gitignore",
		"infra/config/preprod.tfvars", "infra/config/prd.tfvars",
		"infra/config/preprod.tfbackend", "infra/config/prd.tfbackend",
		"infra/cache.tf", "infra/domain.tf",
	} {
		if f := file(t, p, path); f.Unit != "infra" {
			t.Fatalf("%s unit = %q", path, f.Unit)
		}
	}
	tv := file(t, p, "infra/config/preprod.tfvars")
	if !tv.PerEnv {
		t.Fatalf("env-expanded file not marked PerEnv")
	}
	if !strings.Contains(tv.Body, `env`) || !strings.Contains(tv.Body, `"preprod"`) {
		t.Fatalf("env not substituted:\n%s", tv.Body)
	}
	if !strings.Contains(tv.Body, "pre.example.com") {
		t.Fatalf("per-env CUSTOM_DOMAIN missing in preprod tfvars:\n%s", tv.Body)
	}
	if prd := file(t, p, "infra/config/prd.tfvars"); !strings.Contains(prd.Body, "worker_name") {
		t.Fatalf("architecture tfvars not appended to provider tfvars:\n%s", prd.Body)
	}
	vars := file(t, p, "infra/variables.tf")
	if !strings.Contains(vars.Body, "project_code") || !strings.Contains(vars.Body, "custom_domain") {
		t.Fatalf("architecture variables.tf not appended:\n%s", vars.Body)
	}
	if !strings.Contains(vars.Body, `["preprod", "prd"]`) {
		t.Fatalf("ENV_LIST not expanded:\n%s", vars.Body)
	}
}

func TestStackAndDocs(t *testing.T) {
	p := testBuild(t, answers())
	if f := file(t, p, ".github/actions/setup/action.yml"); f.Unit != "stack" {
		t.Fatalf("setup action unit = %q", f.Unit)
	}
	agents := file(t, p, "AGENTS.md")
	if agents.Unit != "docs" {
		t.Fatalf("AGENTS.md unit = %q", agents.Unit)
	}
	if !strings.Contains(agents.Body, "infra") {
		t.Fatalf("AGENTS.md missing infra context:\n%s", agents.Body)
	}
	if strings.Contains(agents.Body, "{{PROJECT}}") {
		t.Fatalf("AGENTS.md tokens not substituted")
	}
	if claude := file(t, p, "CLAUDE.md"); claude.Body != "@AGENTS.md\n" {
		t.Fatalf("CLAUDE.md body = %q", claude.Body)
	}
}

func TestAwsStackFiles(t *testing.T) {
	a := answers()
	a.Provider, a.Architecture, a.Stack = "aws", "aws-ecs", "go-service"
	a.Vars = nil
	p := testBuild(t, a)
	if f := file(t, p, "Dockerfile"); f.Unit != "stack" {
		t.Fatalf("Dockerfile unit = %q", f.Unit)
	}
	file(t, p, "taskdef.json")
	if f := file(t, p, "scripts/deploy-ecs.sh"); f.Mode != 0o755 {
		t.Fatalf("deploy-ecs.sh mode = %o", f.Mode)
	}
}

func TestPagesCustomDomain(t *testing.T) {
	a := answers()
	a.Architecture, a.Stack = "cloudflare-pages", "astro"
	p := testBuild(t, a)
	for _, path := range []string{"infra/pages.tf", "infra/domain.tf"} {
		if f := file(t, p, path); f.Unit != "infra" {
			t.Fatalf("%s unit = %q", path, f.Unit)
		}
	}
	prd := file(t, p, "infra/config/prd.tfvars")
	if !strings.Contains(prd.Body, `custom_domain      = "example.com"`) {
		t.Fatalf("prd custom_domain not substituted:\n%s", prd.Body)
	}
	if !strings.Contains(prd.Body, `pages_project_name = "prd-web-pages-acme-web"`) {
		t.Fatalf("prd pages_project_name wrong:\n%s", prd.Body)
	}
	pre := file(t, p, "infra/config/preprod.tfvars")
	if !strings.Contains(pre.Body, `custom_domain      = "pre.example.com"`) {
		t.Fatalf("preprod custom_domain not substituted:\n%s", pre.Body)
	}
	mk := file(t, p, "Makefile")
	if !strings.Contains(mk.Body, "--project-name=$(ENV)-web-pages-acme-web --branch=main") {
		t.Fatalf("pages deploy does not target the terraform project as production:\n%s", mk.Body)
	}
}

func TestModulesCopied(t *testing.T) {
	fsys := overlay(t, map[string]string{
		"fragments/infra/modules/demo/main.tf":   `resource "null_resource" "x" {}` + "\n",
		"fragments/infra/modules/unused/main.tf": `resource "null_resource" "y" {}` + "\n",
	})
	m, err := validate.Manifest(fsys)
	if err != nil {
		t.Fatal(err)
	}
	spec := m.Architectures["aws-ecs"]
	spec.Modules = []string{"demo"}
	m.Architectures["aws-ecs"] = spec
	p := buildFrom(t, fsys, m, awsAnswers())
	f := file(t, p, "infra/modules/demo/main.tf")
	if f.Unit != "infra" || !strings.Contains(f.Body, "null_resource") {
		t.Fatalf("demo module copied wrong: unit=%q body=%q", f.Unit, f.Body)
	}
	for _, path := range paths(p) {
		if strings.HasPrefix(path, "infra/modules/unused/") {
			t.Fatalf("unlisted module copied: %s", path)
		}
	}
}

func TestProviderlessRender(t *testing.T) {
	fsys := overlay(t, map[string]string{
		"fragments/makefile/deploy/git-only/main.mk": "deploy: ## Deploy\n\techo ok\n",
	})
	m, err := validate.Manifest(fsys)
	if err != nil {
		t.Fatal(err)
	}
	m.Architectures["git-only"] = types.Spec{}
	a := answers()
	a.Provider, a.Architecture, a.Vars = "", "git-only", nil
	p := buildFrom(t, fsys, m, a)
	for _, path := range paths(p) {
		if strings.HasPrefix(path, "infra/") {
			t.Fatalf("providerless render has %s", path)
		}
	}
	if strings.Contains(file(t, p, "Makefile").Body, "infra-init") {
		t.Fatal("providerless Makefile has the terraform part")
	}
	if strings.Contains(file(t, p, ".github/workflows/2-ci-merge.yml").Body, "infra-check") {
		t.Fatal("providerless CI has the infra job")
	}
	if strings.Contains(file(t, p, "AGENTS.md").Body, "# Infrastructure") {
		t.Fatal("providerless AGENTS.md has infra context")
	}
}

func TestInitScriptAssembled(t *testing.T) {
	fsys := overlay(t, map[string]string{
		"fragments/makefile/stack/go-service/init.sh": "echo STACK_PART\n",
		"fragments/makefile/deploy/aws-ecs/init.sh":   "echo ARCH_PART\n",
	})
	m, err := validate.Manifest(fsys)
	if err != nil {
		t.Fatal(err)
	}
	p := buildFrom(t, fsys, m, awsAnswers())
	f := file(t, p, "scripts/init.sh")
	if f.Mode != 0o755 || f.Unit != "makefile" {
		t.Fatalf("init.sh mode=%o unit=%q", f.Mode, f.Unit)
	}
	stack, arch, gh := strings.Index(f.Body, "STACK_PART"), strings.Index(f.Body, "ARCH_PART"), strings.Index(f.Body, "gh auth status")
	if stack == -1 || arch == -1 || gh == -1 || !(stack < arch && arch < gh) {
		t.Fatalf("parts out of order: stack=%d arch=%d gh=%d\n%s", stack, arch, gh, f.Body)
	}
	if mk := file(t, p, "Makefile").Body; !strings.Contains(mk, "init:") || !strings.Contains(mk, "scripts/init.sh") {
		t.Fatalf("Makefile has no init target:\n%s", mk)
	}
}

func TestAwsLambdaRender(t *testing.T) {
	a := Answers{Provider: "aws", Architecture: "aws-lambda", Stack: "node-lambda", Environments: "dual", Project: "acme-web",
		Vars: map[string]map[string]string{"preprod": {"SCHEDULE": ""}, "prd": {"SCHEDULE": "rate(1 hour)"}}}
	p := testBuild(t, a)
	for _, path := range []string{
		"infra/modules/lambda_function/lambda.tf", "infra/modules/iam_role/role.tf",
		"infra/lambda.tf", "infra/schedule.tf", "Dockerfile", "src/index.ts",
	} {
		file(t, p, path)
	}
	if f := file(t, p, "scripts/deploy-lambda.sh"); f.Mode != 0o755 {
		t.Fatalf("deploy-lambda.sh mode = %o", f.Mode)
	}
	if !strings.Contains(file(t, p, "scripts/init.sh").Body, "npm install") {
		t.Fatal("init.sh has no npm install step")
	}
	if prd := file(t, p, "infra/config/prd.tfvars").Body; !regexp.MustCompile(`schedule_expression\s*=\s*"rate\(1 hour\)"`).MatchString(prd) {
		t.Fatalf("prd schedule not set:\n%s", prd)
	}
	if pre := file(t, p, "infra/config/preprod.tfvars").Body; !regexp.MustCompile(`schedule_expression\s*=\s*""`).MatchString(pre) {
		t.Fatalf("preprod schedule not empty:\n%s", pre)
	}
	for _, path := range paths(p) {
		if strings.HasPrefix(path, "infra/modules/apigw") {
			t.Fatalf("lambda without api got %s", path)
		}
	}
}

func TestGoLambdaRender(t *testing.T) {
	p := testBuild(t, Answers{Provider: "aws", Architecture: "aws-lambda", Stack: "go-lambda", Environments: "single", Project: "acme-web"})
	file(t, p, "main.go")
	file(t, p, "Dockerfile")
	if mod := file(t, p, "go.mod").Body; !strings.HasPrefix(mod, "module acme-web\n") {
		t.Fatalf("go.mod:\n%s", mod)
	}
	if !strings.Contains(file(t, p, "scripts/init.sh").Body, "go mod tidy") {
		t.Fatal("init.sh has no go mod tidy step")
	}
}

func TestTmplSuffixStripped(t *testing.T) {
	fsys := overlay(t, map[string]string{
		"fragments/stacks/go-service/files/main.go.tmpl": "package main // {{PROJECT}}\n",
	})
	m, err := validate.Manifest(fsys)
	if err != nil {
		t.Fatal(err)
	}
	p := buildFrom(t, fsys, m, awsAnswers())
	if f := file(t, p, "main.go"); f.Body != "package main // acme-web\n" {
		t.Fatalf("main.go body = %q", f.Body)
	}
	for _, path := range paths(p) {
		if strings.HasSuffix(path, ".tmpl") {
			t.Fatalf("suffix kept: %s", path)
		}
	}
}

func TestAwsLambdaApiRender(t *testing.T) {
	a := Answers{Provider: "aws", Architecture: "aws-lambda-api", Stack: "node-lambda", Environments: "dual", Project: "acme-web",
		Vars: map[string]map[string]string{
			"preprod": {"CUSTOM_DOMAIN": "", "ZONE_NAME": ""},
			"prd":     {"CUSTOM_DOMAIN": "api.example.com", "ZONE_NAME": "example.com"},
		}}
	p := testBuild(t, a)
	for _, path := range []string{"infra/api.tf", "infra/domain.tf", "infra/modules/apigw/api.tf", "infra/lambda.tf", "scripts/deploy-lambda.sh"} {
		file(t, p, path)
	}
	prd := file(t, p, "infra/config/prd.tfvars").Body
	if !strings.Contains(prd, `"api.example.com"`) || !strings.Contains(prd, `"example.com"`) {
		t.Fatalf("prd domain inputs missing:\n%s", prd)
	}
	for _, path := range paths(p) {
		if path == "infra/schedule.tf" {
			t.Fatal("api architecture got the schedule")
		}
	}
}

func TestS3CloudfrontRender(t *testing.T) {
	p := testBuild(t, Answers{Provider: "aws", Architecture: "aws-s3-cloudfront", Stack: "astro", Environments: "single", Project: "acme-web",
		Vars: map[string]map[string]string{"prd": {"CUSTOM_DOMAIN": "", "ZONE_NAME": ""}}})
	for _, path := range []string{"infra/site.tf", "infra/rewrite.tf", "infra/certificate.tf", "infra/modules/cloudfront_s3_origin/cloudfront.tf", "scripts/deploy-s3.sh"} {
		file(t, p, path)
	}
	if !strings.Contains(file(t, p, "Makefile").Body, "DIST ?= dist") {
		t.Fatal("Makefile has no DIST default")
	}
	if strings.Contains(file(t, p, "AGENTS.md").Body, "Cloudflare Pages") {
		t.Fatal("AGENTS.md for an S3 site mentions Cloudflare Pages")
	}
}

func tauriAnswers() Answers {
	return Answers{Architecture: "github-release", Stack: "tauri", Environments: "dual", Project: "acme-app"}
}

func TestTauriRender(t *testing.T) {
	p := testBuild(t, tauriAnswers())
	for _, path := range paths(p) {
		if strings.HasPrefix(path, "infra/") {
			t.Fatalf("providerless tauri render has %s", path)
		}
	}
	prd := job(t, file(t, p, ".github/workflows/4-deploy-prd.yml").Body, "deploy")
	for _, want := range []string{
		`fromJSON('["ubuntu-latest", "macos-latest"]')`, `contents: "write"`,
		"TAURI_SIGNING_PRIVATE_KEY: ${{ secrets.TAURI_SIGNING_PRIVATE_KEY }}",
		"TAURI_UPDATER_PUBKEY: ${{ vars.TAURI_UPDATER_PUBKEY }}",
		"GH_TOKEN: ${{ github.token }}", "make deploy ENV=prd",
	} {
		if !strings.Contains(prd, want) {
			t.Fatalf("prd deploy job missing %q:\n%s", want, prd)
		}
	}
	initSh := file(t, p, "scripts/init.sh").Body
	if !strings.Contains(initSh, "tauri signer generate") || !strings.Contains(initSh, "npm install") {
		t.Fatalf("init.sh lacks key generation or npm install:\n%s", initSh)
	}
	conf := file(t, p, "src-tauri/tauri.conf.json").Body
	if !strings.Contains(conf, `"createUpdaterArtifacts": true`) || !strings.Contains(conf, "acme-app") {
		t.Fatalf("tauri.conf.json:\n%s", conf)
	}
}

func TestIconsByteExact(t *testing.T) {
	p := testBuild(t, tauriAnswers())
	src := "fragments/stacks/tauri/files/src-tauri/icons"
	entries, err := fs.ReadDir(templates, src)
	if err != nil || len(entries) == 0 {
		t.Fatalf("no icons under %s: %v", src, err)
	}
	for _, e := range entries {
		want, err := fs.ReadFile(templates, src+"/"+e.Name())
		if err != nil {
			t.Fatal(err)
		}
		if got := file(t, p, "src-tauri/icons/"+e.Name()).Body; got != string(want) {
			t.Fatalf("%s changed in rendering (%d bytes -> %d)", e.Name(), len(want), len(got))
		}
	}
}
