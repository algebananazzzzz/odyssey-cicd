# New Architectures Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add `aws-lambda`, `aws-lambda-api`, `aws-s3-cloudfront` and providerless `github-release` architectures, stacks `node-lambda`, `go-lambda`, `tauri`, shared Terraform modules, and a `make init` target in every generated project.

**Architecture:** The engine gains four manifest fields (`modules`, `runners`, `release`, providerless `provider`), five engine tokens, a deploy-marker hook and an assembled `scripts/init.sh`. Everything else is fragments: Terraform modules under `fragments/infra/modules/`, architecture `.tf`/Makefile/scripts, and stack starter code. Workflows stay identical across projects.

**Tech Stack:** Go 1.24 (odyssey-cli), Terraform >= 1.14 with `hashicorp/aws ~> 6.0` and `hashicorp/null`, bash, GitHub Actions, `gh`, Node 22 + TypeScript + esbuild + vitest, Go + `aws-lambda-go`, Tauri 2 (Rust stable).

**Spec:** `docs/superpowers/specs/2026-12-04-new-architectures-design.md`

## Global Constraints

- Work on branch `feat/new-architectures`; never commit to `main`.
- Commit subjects imperative, Conventional Commits style (`feat:`, `test:`, `docs:`), no generated-by or co-author footer.
- No em dashes in any file or message. Comments explain why, never what. No README or doc files beyond those named here.
- Resource names `{env}-{layer}-{resource}-{project}`; Lambda and ECR use layer `app`, API Gateway `api`, bucket and CDN `web`.
- Terraform: `required_version >= 1.14`; aws provider `~> 6.0` in `providers.tf`, `>= 6.0` in each module's `terraform.tf`. No credential is ever a Terraform variable.
- Workflow steps only call `make <target>`; no tool names (`tauri-action`, `docker build`) in workflow YAML.
- Engine tokens are `{{UPPER}}`; `${{ }}` belongs to GitHub and must survive rendering.
- A failure is never swallowed: scripts `set -euo pipefail`, no `|| true` that hides a real error, no default that masks a missing value.
- Tests must be able to fail: every new test is run once against the unimplemented code and seen failing.

## Review Focus

1. `make init` run with no terminal (CI, agents, `odyssey-cli new --init` headless) must exit 1 with the missing names listed, never block on a prompt. Test: Task 4 `TestInitNoTTYListsMissing`.
2. `make init` re-run on a fully configured repo must set nothing and report everything set. Test: Task 4 `TestInitSkipsWhatIsSet`.
3. Secrets must never appear in argv (visible in `ps`, shell history, CI logs). Test: Task 4 `TestInitSecretsViaStdin` asserts the fake `gh` saw the value on stdin and not in its arguments.
4. A providerless project must render with no `infra/`, no Terraform Makefile part, no infra CI job, and the default single-runner projects must render `runs-on` unchanged in behavior. Tests: Task 3 `TestProviderlessRender`, Task 2 `TestDefaultRunners`.
5. Binary starter files (Tauri icons) must reach the generated project byte-for-byte. Test: Task 11 `TestIconsByteExact`.

---

## File Map

Engine (Go):
- `internal/types/types.go`: `Spec` gains `Modules`, `Runners`, `Release`; `Bootstrap` type and field removed.
- `internal/render/render.go`: renderer carries the architecture spec and GitHub metadata; new tokens; deploy-marker hook.
- `internal/render/compose.go`: module copying, `scripts/init.sh` assembly.
- `internal/validate/validate.go`: providerless allowed, module dirs checked, new engine vars.
- `internal/cli/headless.go`, `internal/cli/find.go`, `internal/cli/output.go`, `internal/tui/forms.go`, `internal/tui/wizard.go`, `main.go`: providerless resolution, `--init`, `Next` output.
- Tests beside each file; `internal/render/combos_test.go` (build tag `combos`).

Fragments:
- `fragments/infra/modules/{lambda_function,iam_role,apigw,apigw_lambda_integration,apigw_domain_integration,cloudfront_s3_origin}/`
- `fragments/infra/architecture/{aws-lambda,aws-lambda-api,aws-s3-cloudfront}/`
- `fragments/makefile/deploy/{aws-lambda,aws-lambda-api,aws-s3-cloudfront,github-release}/`
- `fragments/makefile/init/{base.sh,github.sh}`
- `fragments/makefile/stack/{node-lambda,go-lambda,tauri}/`, `fragments/stacks/{node-lambda,go-lambda,tauri}/`
- `fragments/workflows/deploy/{single,dual}/*.yml`, `fragments/makefile/base.mk`, `fragments/infra/context.md`, `fragments/stacks/astro/context.md`
- `manifest.yml`, `skills/odyssey/SKILL.md`, `README.md`

Source material (read-only, shallow clones): `/tmp/claude-1001/s/686243331675/scratchpad/repos/{terraform-modules,KaiwenCreamBot,nubenube}`. If the scratchpad was cleared, re-clone with `gh repo clone algebananazzzzz/<name> -- --depth 1`; `terraform-modules` needs full history only for nothing, `main` HEAD is the source.

---

### Task 1: Modules field and module copying

**Files:**
- Modify: `internal/types/types.go`, `internal/render/compose.go`, `internal/validate/validate.go`, `fragments/infra/context.md`
- No module fragments yet (Task 6 adds them); tests use an in-memory templates overlay.
- Test: `internal/render/compose_test.go`, `internal/validate/validate_test.go` (new)

**Interfaces:**
- Produces: `types.Spec.Modules []string` (`yaml:"modules,omitempty"`); generated files `infra/modules/<name>/<file>` with unit `"infra"`; `validate.references` error `architecture %q: module %q: <DirExists error>`.

- [ ] **Step 1: Write failing tests**

In `compose_test.go`, `TestModulesCopied`: build from an `fstest.MapFS` overlay of the real templates (copy `os.DirFS("../..")` entries into a MapFS, then add `fragments/infra/modules/demo/main.tf` = `resource "null_resource" "x" {}` and `fragments/infra/modules/unused/main.tf`), with `m.Architectures["aws-ecs"]` given `Modules: []string{"demo"}`, answers aws/aws-ecs/go-service. Assert `infra/modules/demo/main.tf` exists with unit `infra` and body containing `null_resource`; assert no path starts with `infra/modules/unused/`.

In `validate_test.go`, `TestReferencesMissingModule`: temp dir copy of `fragments/` (use `os.CopyFS`), manifest with `aws-ecs` `Modules: ["nope"]`; `references(root, m)` returns an error containing `module "nope"`.

- [ ] **Step 2: Run and see them fail**

Run: `go test ./internal/render -run TestModulesCopied ./internal/validate -run TestReferencesMissingModule`
Expected: compile error (`Modules` undefined).

- [ ] **Step 3: Implement**

Add the field. In `compose.infra()`, after the architecture walk, for each name in `m.Architectures[arch].Modules` copy `infra/modules/<name>` with `r.copyDir(src, "infra/modules/"+name, "infra")`. `compose` needs the manifest: it already receives `m`; pass the spec into `infra()`. In `validate.references`, inside the architectures loop, `utils.DirExists(root, "infra/modules/"+name)` for each module.

Rewrite the second paragraph and the "There is no `main.tf`…" paragraph of `fragments/infra/context.md` so it states: modules live only in `infra/modules/`, arrive from odyssey at generate time, belong to the project afterwards (edit in place, no upstream sync); the project's own resources still go in flat subject files. Remove "no `modules/`" from the opening paragraph.

- [ ] **Step 4: Run tests, then the whole suite**

Run: `go test ./... && go run . validate`
Expected: PASS, validate prints no error.

- [ ] **Step 5: Commit**

```bash
git checkout -b feat/new-architectures
git add -A internal fragments/infra/context.md
git commit -m "feat: copy architecture-listed terraform modules into generated infra"
```

---

### Task 2: Runner matrix, deploy permissions, deploy-marker hook

**Files:**
- Modify: `internal/types/types.go`, `internal/render/render.go`, `internal/validate/validate.go`, `fragments/workflows/deploy/dual/3-deploy-preprod.yml`, `fragments/workflows/deploy/dual/4-deploy-prd.yml`, `fragments/workflows/deploy/single/3-deploy.yml`
- Test: `internal/render/render_test.go`

**Interfaces:**
- Consumes: Task 1 `Spec`.
- Produces: `Spec.Runners []string` (`yaml:"runners,omitempty"`), `Spec.Release bool` (`yaml:"release,omitempty"`); tokens `{{RUNNERS}}` (rendered `["ubuntu-latest"]` style, default `["ubuntu-latest"]`) and `{{DEPLOY_CONTENTS}}` (`write` if `Release`, else `read`); hook file `fragments/makefile/deploy/<arch>/workflows/deploy.yml` replacing the `# >>> deploy` marker body in deploy workflows.

- [ ] **Step 1: Write failing tests**

`TestDefaultRunners`: default answers (cloudflare-worker). In `3-deploy-preprod.yml` and `4-deploy-prd.yml`: body contains `runner: ["ubuntu-latest"]`, `runs-on: ${{ matrix.runner }}`, `max-parallel: 1`, `contents: read` inside the deploy job (assert the substring `contents: read` appears after `deploy:`), and still contains `make deploy ENV=prd` in the prd file.

`TestRunnersAndReleaseFromArchitecture`: overlay MapFS as in Task 1; set `m.Architectures["cloudflare-worker"]` `Runners: ["ubuntu-latest","macos-latest"]`, `Release: true`, and add `fragments/makefile/deploy/cloudflare-worker/workflows/deploy.yml` with body `      - name: custom\n        run: make deploy ENV={{ENV}} CUSTOM=1\n`. Assert prd deploy body contains `["ubuntu-latest", "macos-latest"]`, `contents: write`, `make deploy ENV=prd CUSTOM=1`, and does not contain `name: 🚀 Deploy\n`. Assert the preprod file contains `ENV=preprod CUSTOM=1`. Assert no generated file path contains `/workflows/deploy.yml` outside `.github/` (the hook file is not copied as a project file).

- [ ] **Step 2: Run, see fail**

Run: `go test ./internal/render -run 'TestDefaultRunners|TestRunnersAndRelease'`
Expected: FAIL.

- [ ] **Step 3: Implement**

In each of the three deploy workflow files, the `deploy` job (only that job) gets:

```yaml
    strategy:
      max-parallel: 1
      fail-fast: true
      matrix:
        runner: {{RUNNERS}}
    runs-on: ${{ matrix.runner }}
```

replacing `runs-on: ubuntu-latest`, and its `permissions.contents` becomes `{{DEPLOY_CONTENTS}}`. `tag` and `promote` jobs are unchanged.

`renderer` gains `arch types.Spec` set in `Build` from `m.Architectures[types.Architecture(a.Architecture)]`. `subst` engine map adds `RUNNERS` (same quoting as `ENV_LIST`) and `DEPLOY_CONTENTS`. In `workflows()`, read `makefile/deploy/<arch>/workflows/deploy.yml` if it exists; for files under `workflows/deploy/`, `fillMarker(text, "deploy", body, false)` when it exists, else keep as today. Add `RUNNERS`, `DEPLOY_CONTENTS` to `validate.engineVars`.

- [ ] **Step 4: Run all tests**

Run: `go test ./... && go run . validate`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -A internal fragments/workflows
git commit -m "feat: let architectures set deploy runners, release permission and deploy step"
```

---

### Task 3: Providerless architectures

**Files:**
- Modify: `internal/validate/validate.go`, `internal/cli/headless.go`, `internal/cli/find.go`, `internal/tui/forms.go`, `internal/tui/wizard.go`
- Test: `internal/cli/headless_test.go`, `internal/cli/find_test.go`, `internal/render/compose_test.go`, `internal/validate/validate_test.go`, `internal/tui/wizard_test.go`

**Interfaces:**
- Produces: an architecture with no `provider` key is valid; `Infer` resolves it with `a.Provider == ""`; `Missing` lists `--provider` only when both provider and architecture are empty; `find` and `Report` print provider `none`; the wizard's provider select offers option label `none (git only)` with value `""`.

- [ ] **Step 1: Write failing tests**

All use `manifest(t)` plus `m.Architectures["git-only"] = types.Spec{}` and `m.Stacks["nextjs"]` with `git-only` appended to its architectures (no fragment dirs needed for CLI tests).

- `TestInferProviderless`: `Answers{Architecture: "git-only"}` → no error, `a.Provider == ""`.
- `TestMissingProviderless`: after that Infer, `Missing(...)` has no `--provider` entry.
- `TestReportProviderNone`: `Report` output for that answer contains `provider      none`.
- `find_test.go` `TestRowsProviderNone`: `Rows(m)` row for `nextjs`/`git-only` prints `none` in the provider column of the list output.
- `validate_test.go` `TestReferencesProviderless`: a temp copy of fragments plus `makefile/deploy/git-only/main.mk`, manifest with `git-only: {}` → `references` returns nil.
- `compose_test.go` `TestProviderlessRender`: overlay with `fragments/makefile/deploy/git-only/main.mk` (`deploy: ## Deploy\n\techo ok\n`) and the arch added to the overlay manifest; answers stack nextjs, architecture git-only, provider "". Assert: no path starts with `infra/`; Makefile has no `infra-init`; `2-ci-merge.yml` has no `infra-check`; `AGENTS.md` does not contain `# Infrastructure`.
- `wizard_test.go` `TestProviderOptionsIncludeNone`: the provider select built by `architectureForm` has an option with value `""` and label `none (git only)`. Follow the existing wizard tests' style for reaching form fields.

- [ ] **Step 2: Run, see fail**

Run: `go test ./internal/...`
Expected: FAIL on the new tests.

- [ ] **Step 3: Implement**

`validate.references`: skip the provider-declared check when `spec.Provider == ""`. `headless.Missing`: guard `--provider` with `a.Provider == "" && a.Architecture == ""`. `Report`: when `a.Architecture != ""` and `a.Provider == ""`, print the provider row with value `none`. `find.go`: render empty provider as `none` in list and card. `forms.go`: append `huh.NewOption("none (git only)", "")` to the provider options. `wizard.New`: the "all answered" condition drops `a.Provider != ""` and relies on `Infer` succeeding with architecture, stack and environments set.

- [ ] **Step 4: Run all tests**

Run: `go test ./... && go run . validate`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -A internal
git commit -m "feat: support architectures without a cloud provider"
```

---

### Task 4: `make init` and `--init`

**Files:**
- Create: `fragments/makefile/init/base.sh`, `fragments/makefile/init/github.sh`, `internal/render/initscript_test.go`
- Modify: `internal/types/types.go` (remove `Bootstrap`), `internal/render/render.go` (`Plan.Bootstrap` removed, tokens), `internal/render/compose.go` (assemble init), `internal/validate/validate.go` (engine vars), `internal/cli/output.go` (+ test), `main.go`, `fragments/makefile/base.mk`, `skills/odyssey/SKILL.md`, `README.md`
- Test: `internal/render/compose_test.go`, `internal/render/initscript_test.go`, `internal/cli/output_test.go`

**Interfaces:**
- Consumes: Task 2 `renderer.arch`; `metadata()` GitHub lists.
- Produces: generated `scripts/init.sh` (unit `makefile`, mode 0755) = `makefile/init/base.sh` + `makefile/stack/<stack>/init.sh`? + `makefile/deploy/<arch>/init.sh`? + `makefile/init/github.sh`, joined by `appendTo`; Makefile target `init`; tokens `{{GITHUB_VARIABLES}}`, `{{GITHUB_SECRETS}}`, `{{ENVS}}` (space-separated); `cli.Next(p *render.Plan) string`; `cli.RunInit(dir string) error`; flag `--init`.

The GitHub section must use exactly these `gh` calls (the test's fake `gh` implements only these):

```
gh auth status
gh repo view --json nameWithOwner --jq .nameWithOwner
gh variable list --json name --jq '.[].name'
gh api "repos/$repo/actions/organization-variables" --paginate --jq '.variables[].name'
gh api -X PUT "repos/$repo/environments/$env" --silent
gh secret list --env "$env" --json name --jq '.[].name'
gh variable set "$name" --body "$value"
gh secret set "$name" --env "$env"            # value on stdin
```

Value lookup for an unset name, first non-empty wins: secrets `${ENV_UPPER}_${NAME}` (env `prd` → `PRD_`, `preprod` → `PREPROD_`), then `$NAME`; variables `$NAME`. Then, only if `[ -t 0 ]`, prompt (`read -r` for variables, `read -rs` for secrets). Unset after that and no TTY: collect; at the end print `missing:` then one line per item `  <scope> <NAME>  (export <ENVVAR>)` and `exit 1`. Final output: a table `scope  name  set|unset` for every name in every scope.

- [ ] **Step 1: Write failing tests**

`initscript_test.go` helpers: render answers aws/aws-ecs/go-service/dual into `t.TempDir()` via `Plan.Apply`; write a fake `gh` (bash) into a bin dir prepended to `PATH`. The fake: answers `auth status` with exit 0; `repo view` prints `acme/web`; `variable list` prints `$FAKE_VARS` (newline-separated); the org-variables `api` call prints `$FAKE_ORG_VARS`; `api -X PUT` exits 0; `secret list --env E` prints the value of env `FAKE_SECRETS_E`; `variable set N --body V` appends `var N V` to `$FAKE_LOG`; `secret set N --env E` appends `secret E N argv=<all args> stdin=<stdin>` to `$FAKE_LOG`. Run `bash scripts/init.sh` with `cmd.Stdin` = empty reader (not a TTY) and a clean env (`PATH`, `HOME`, `FAKE_*` only).

- `TestInitNoTTYListsMissing`: nothing set, no values → exit code 1; stdout+stderr contain `STATE_BUCKET`, `AWS_REGION`, `AWS_ROLE_ARN`, `PRD_AWS_ROLE_ARN`, `PREPROD_AWS_ROLE_ARN`; `$FAKE_LOG` has no `var`/`secret` lines.
- `TestInitSetsFromEnv`: env `STATE_BUCKET=b`, `AWS_REGION=r`, `PREPROD_AWS_ROLE_ARN=pre`, `AWS_ROLE_ARN=shared` → exit 0; log contains `var STATE_BUCKET b`, `var AWS_REGION r`, `secret preprod AWS_ROLE_ARN` with `stdin=pre`, `secret prd AWS_ROLE_ARN` with `stdin=shared`.
- `TestInitSecretsViaStdin`: from the previous run's log, no `secret` line's `argv=` part contains `pre` or `shared`.
- `TestInitSkipsWhatIsSet`: `FAKE_VARS=AWS_REGION`, `FAKE_ORG_VARS=STATE_BUCKET`, `FAKE_SECRETS_preprod=AWS_ROLE_ARN`, `FAKE_SECRETS_prd=AWS_ROLE_ARN`, no value env → exit 0, empty log, output table shows `set` for all four.
- `TestInitNoRepo`: fake `repo view` exits 1 → script exits non-zero and output contains `gh repo create`.

`compose_test.go` `TestInitScriptAssembled`: overlay adds `fragments/makefile/stack/go-service/init.sh` = `echo STACK_PART\n` and `fragments/makefile/deploy/aws-ecs/init.sh` = `echo ARCH_PART\n`; `scripts/init.sh` exists, mode 0755, and `STACK_PART` index < `ARCH_PART` index < index of `gh auth status`; Makefile contains `init:` and `scripts/init.sh`.

`output_test.go`: replace `TestPrintBootstrap` and the checklist test with `TestNext`: `Next(&render.Plan{Dir: "./acme"})` contains `cd ./acme && make init`.

- [ ] **Step 2: Run, see fail**

Run: `go test ./internal/render ./internal/cli`
Expected: FAIL.

- [ ] **Step 3: Implement**

Fragments: `base.sh` holds the shebang, `set -euo pipefail`, and `cd` to the repo root (`cd "$(dirname "$0")/.."`). `github.sh` implements the section above with `variables=({{GITHUB_VARIABLES}})`, `secrets=({{GITHUB_SECRETS}})`, `envs=({{ENVS}})`. It fails with `install gh` / `run gh auth login` messages when `gh` is absent or unauthenticated.

Engine: `compose` calls a new `r.initScript()` after `makefile()`; it `appendTo("scripts/init.sh", …, "makefile", "", false)` for each present part in the order above. `Build` stores `metadata()`'s `types.Github` on the renderer before `compose` so `subst` can render the two list tokens. `base.mk`: add `init` to `.PHONY` and `init: ## One-time setup + GitHub configuration` with recipe `scripts/init.sh`. Add `GITHUB_VARIABLES`, `GITHUB_SECRETS`, `ENVS` to `validate.engineVars`.

CLI: delete `types.Bootstrap`, `Spec.Bootstrap`, `Plan.Bootstrap`, `PrintBootstrap`, `RunBootstrap`, `Checklist`. Add `Next(p) string` (`next: cd <dir> && make init` plus one line naming what it configures: the variable and secret names) and `RunInit(dir) error` (`exec.Command("make", "init")`, `Dir`, stdio attached). `main.go`: flag `--init` ("run make init after apply"); `finish` and `runTUI` call `RunInit` when set, else print `Next`. In `runTUI`, when `--init` was not passed, ask with a plain `huh.NewConfirm().Title("Run make init now?")` after the wizard exits; yes → `RunInit`.

Docs: `SKILL.md` flag table row becomes `--init | run make init in the new directory after apply (needs gh auth and an existing GitHub repo; non-interactive without a terminal: set values as env vars)`; step 1 of "after generation" drops the bootstrap sentence; step 2 becomes "run `make init`, supplying values as env vars when there is no terminal (`STATE_BUCKET=… PRD_AWS_ROLE_ARN=… make init`)". `README.md` Use block gains `odyssey-cli new … --init`.

- [ ] **Step 4: Run all tests**

Run: `go test ./... && go run . validate`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add -A internal main.go fragments/makefile skills README.md
git commit -m "feat: replace bootstrap commands with an idempotent make init"
```

---

### Task 5: Render-every-combination test

**Files:**
- Create: `internal/render/combos_test.go` (first line `//go:build combos`)

**Interfaces:**
- Consumes: `Build`, `Plan.Apply`, `Asks`, `Shapes`.
- Produces: `go test -tags combos ./internal/render -run TestCombos -v`, used as the verification command by Tasks 7 to 11.

- [ ] **Step 1: Install tools if missing**

Run: `terraform version || (curl -fsSLo /tmp/tf.zip https://releases.hashicorp.com/terraform/1.14.0/terraform_1.14.0_linux_amd64.zip && unzip -o /tmp/tf.zip -d ~/.local/bin)`; `actionlint -version || go install github.com/rhysd/actionlint/cmd/actionlint@latest`. If 1.14.0 is not the newest 1.14.x, use the newest.

- [ ] **Step 2: Write `TestCombos`**

For every stack × each of its architectures × every shape: subtest named `stack/arch/shape`; answers with project `acme-web`, provider from the architecture, every optional `Ask` empty; `Apply` into `t.TempDir()`. Then, failing the subtest on any non-zero exit with the command output: `make -C <dir> help`; `bash -n` on every `*.sh`; `actionlint` on `.github/workflows/*.yml` (run with `-shellcheck=` disabled to keep the check to workflow structure); when `infra/` exists, `terraform -chdir=infra fmt -check -recursive`, `terraform -chdir=infra init -backend=false -input=false`, `terraform -chdir=infra validate`. `t.Fatal` (not skip) when `terraform` or `actionlint` is missing: the tag is opt-in, so a missing tool is a failure.

- [ ] **Step 3: Run against current templates**

Run: `go test -tags combos ./internal/render -run TestCombos -v`
Expected: PASS for the existing combinations. If an existing combination fails, stop and report it: that is a pre-existing bug, not something to fix silently in this task.

- [ ] **Step 4: Commit**

```bash
git add internal/render/combos_test.go
git commit -m "test: render every manifest combination and validate the output"
```

---

### Task 6: Port Terraform modules

**Files:**
- Create: `fragments/infra/modules/{lambda_function,iam_role,apigw,apigw_lambda_integration,apigw_domain_integration,cloudfront_s3_origin}/*.tf`

**Interfaces:**
- Produces: modules with the source repo's interfaces (outputs `function`, `role`, `api`, `stage`, `distribution`, `domain_name`, …) plus:
  - `cloudfront_s3_origin`: `variable "cloudfront_comment"` (string, default `null`) set as the distribution's `comment`; `variable "cloudfront_function_associations"` (list of `object({event_type = string, function_arn = string})`, default `[]`) rendered as dynamic `function_association` blocks in `default_cache_behavior`.

- [ ] **Step 1: Copy**

`cp` the six module dirs' `*.tf` files from `terraform-modules` `main` (HEAD `9c62f49` or later). No `README.md`.

- [ ] **Step 2: Edit**

In each `terraform.tf`: `required_version = ">= 1.14"`, aws `version = ">= 6.0"`. Add the two `cloudfront_s3_origin` inputs above. `terraform fmt -recursive fragments/infra/modules`.

- [ ] **Step 3: Validate each module standalone**

Run, per module: `terraform -chdir=fragments/infra/modules/<m> init -backend=false -input=false && terraform -chdir=fragments/infra/modules/<m> validate`, then `rm -rf fragments/infra/modules/<m>/.terraform fragments/infra/modules/<m>/.terraform.lock.hcl`.
Expected: `Success! The configuration is valid.` for all six. Fix any aws 6.x incompatibility in place.

- [ ] **Step 4: Confirm nothing stray, run suite**

Run: `git status --porcelain fragments/infra/modules | grep -v '\.tf$'` prints nothing; `go test ./... && go run . validate` PASS.

- [ ] **Step 5: Commit**

```bash
git add fragments/infra/modules
git commit -m "feat: add lambda, iam, api gateway and cloudfront terraform modules"
```

---

### Task 7: `aws-lambda` architecture with `node-lambda` stack

**Files:**
- Create: `fragments/infra/architecture/aws-lambda/{ecr.tf,iam.tf,lambda.tf,schedule.tf,variables.tf,config/{{ENV}}.tfvars}`, `fragments/makefile/deploy/aws-lambda/{main.mk,context.md,scripts/deploy-lambda.sh}`, `fragments/makefile/stack/node-lambda/{main.mk,init.sh}`, `fragments/stacks/node-lambda/{context.md,.github/actions/setup/action.yml,files/...}`
- Modify: `manifest.yml`
- Test: `internal/render/compose_test.go`

**Interfaces:**
- Consumes: Task 1 modules copying, Task 4 init parts, Task 6 `lambda_function` and `iam_role`.
- Produces: resources `aws_ecr_repository.this` (`{env}-app-ecr-{project}`), `module.execution_role` (`{env}-app-iamrole-{project}-lambda`), `module.lambda_function` (`{env}-app-func-{project}`); variables `schedule_expression`, `schedule_timezone` (default `"Asia/Singapore"`), `lambda_timeout` (30), `lambda_memory_size` (1024); script `scripts/deploy-lambda.sh` reading `ENV`, `PROJECT`, optional `TAG`, `AWS_REGION`. Task 9 copies these `.tf` files.

Manifest:

```yaml
  aws-lambda:
    provider: aws
    modules: [lambda_function, iam_role]
    inputs:
      SCHEDULE: {optional: true}
```

and `node-lambda: {architectures: [aws-lambda]}` (Task 9 adds `aws-lambda-api`).

- [ ] **Step 1: Write failing test**

`TestAwsLambdaRender`: answers aws/aws-lambda/node-lambda/dual, `Vars` preprod `SCHEDULE=""`, prd `SCHEDULE="rate(1 hour)"`. Assert files: `infra/modules/lambda_function/lambda.tf`, `infra/modules/iam_role/role.tf`, `infra/lambda.tf`, `infra/schedule.tf`, `scripts/deploy-lambda.sh` (mode 0755), `Dockerfile`, `src/index.ts`, `scripts/init.sh` containing `npm install`. `infra/config/prd.tfvars` contains `schedule_expression = "rate(1 hour)"`; preprod contains `schedule_expression = ""`. No `infra/modules/apigw`.

- [ ] **Step 2: Run, see fail**

Run: `go test ./internal/render -run TestAwsLambdaRender`
Expected: FAIL (unknown architecture).

- [ ] **Step 3: Infra fragments**

From KaiwenCreamBot `infra/{ecr,iam,lambda,eventbridge-scheduler}.tf`, applying the spec's `aws-lambda` section: ECR `IMMUTABLE`, `scan_on_push = true`, untagged-expiry lifecycle policy copied from `aws-ecs/ecr.tf`; placeholder `null_resource` using `data.aws_region.current.region` (aws 6 attribute) and `docker build --platform linux/amd64`; `terraform { required_providers { null = { source = "hashicorp/null", version = "~> 3.2" } } }` at the top of `ecr.tf`; module sources `./modules/<name>`; scheduler resources `count = var.schedule_expression == "" ? 0 : 1` and references indexed `[0]`. No DynamoDB, no Telegram variables.

- [ ] **Step 4: Deploy fragments**

`main.mk`: `deploy: ## Deploy to ENV` → `ENV=$(ENV) PROJECT={{PROJECT}} scripts/deploy-lambda.sh`. Script per spec ("mirrors `deploy-ecs.sh`"): image `<registry>/<env>-app-ecr-<project>:<TAG>`, `docker build --platform linux/amd64`, push, `aws lambda update-function-code --function-name <env>-app-func-<project> --image-uri …`, `aws lambda wait function-updated --function-name …`; prints the image URI on stdout, everything else to stderr. `context.md` in the shape of `aws-ecs/context.md`: contract (root `Dockerfile` producing a Lambda image), what Terraform owns vs the deploy, the `SCHEDULE` input (EventBridge Scheduler expression, empty disables).

- [ ] **Step 5: Stack fragments**

`files/`: `package.json` (`"type": "module"`, scripts `build` = `esbuild src/index.ts --bundle --platform=node --target=node22 --format=cjs --outfile=dist/index.js`, `test` = `vitest run`; devDependencies typescript, esbuild, vitest, prettier, eslint, typescript-eslint, `@types/aws-lambda`, `@types/node`), `tsconfig.json` (strict, noEmit), `eslint.config.js`, `.prettierignore` (`dist`), `.gitignore` (`node_modules`, `dist`), `src/index.ts` (handler returning `{ statusCode: 200, body: <greeting> }`), `src/index.test.ts` (asserts `statusCode` 200 and the body), `Dockerfile` (two-stage: `node:22` runs `npm ci` and `npm run build`; `public.ecr.aws/lambda/nodejs:22` copies `dist/index.js` to `${LAMBDA_TASK_ROOT}`, `CMD ["index.handler"]`). `main.mk` as `node-puppeteer`'s (`setup`, `check`, `test`, `build`). `init.sh`: `[ -f package-lock.json ] || npm install`. Setup action: setup-node 22 with npm cache, then `make setup`. `context.md`: what the handler is, the response shape and why (API Gateway proxy format, ignored by scheduled invokes), the targets.

- [ ] **Step 6: Verify**

Run: `go test ./... && go run . validate && go test -tags combos ./internal/render -run 'TestCombos/node-lambda' -v`
Expected: PASS.

Then render a real project and run it: `go run . new --stack node-lambda --architecture aws-lambda --environments dual --project acme-fn --dir /tmp/claude-1001/s/686243331675/scratchpad/acme-fn --yes` then in that dir: `npm install && make setup check test build && docker build --platform linux/amd64 -t acme-fn .`
Expected: all succeed; `docker run --rm -p 9000:8080 acme-fn` + `curl -s localhost:9000/2015-03-31/functions/function/invocations -d '{}'` returns `"statusCode":200`.

- [ ] **Step 7: Commit**

```bash
git add -A manifest.yml fragments internal/render/compose_test.go
git commit -m "feat: add aws-lambda architecture and node-lambda stack"
```

---

### Task 8: `go-lambda` stack

**Files:**
- Create: `fragments/makefile/stack/go-lambda/{main.mk,init.sh}`, `fragments/stacks/go-lambda/{context.md,.github/actions/setup/action.yml,files/{go.mod,main.go,main_test.go,Dockerfile,.gitignore}}`
- Modify: `manifest.yml` (`go-lambda: {architectures: [aws-lambda]}`)
- Test: `internal/render/compose_test.go`

**Interfaces:**
- Consumes: Task 7 architecture.
- Produces: handler `func handler(ctx context.Context, req events.APIGatewayV2HTTPRequest) (events.APIGatewayV2HTTPResponse, error)` in `main.go`.

- [ ] **Step 1: Failing test** `TestGoLambdaRender`: answers aws/aws-lambda/go-lambda/single; `go.mod` body starts `module acme-web`; `main.go`, `Dockerfile` exist; `scripts/init.sh` contains `go mod tidy`.
- [ ] **Step 2: Run, see fail.** `go test ./internal/render -run TestGoLambdaRender`
- [ ] **Step 3: Implement.** `go.mod`: `module {{PROJECT}}`, go version matching `go-service`'s setup default, require `github.com/aws/aws-lambda-go` (latest). `main_test.go` asserts status 200 and body. `Dockerfile` (AWS's documented Go pattern): `golang` build stage running `CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o main .`; runtime `public.ecr.aws/lambda/provided:al2023`, `COPY --from=build /src/main ./main`, `ENTRYPOINT ["./main"]`. `main.mk` as `go-service`'s with `build` = `go build -o bin/{{PROJECT}} .`. `init.sh`: `[ -f go.sum ] || go mod tidy`. Setup action copied from `go-service`. `context.md` per spec.
- [ ] **Step 4: Verify.** `go test ./... && go run . validate && go test -tags combos ./internal/render -run 'TestCombos/go-lambda' -v`; render to the scratchpad, then `go mod tidy && make setup check test build && docker build --platform linux/amd64 -t acme-go .` and the same `docker run` + `curl` check as Task 7. Expected: `"statusCode":200`.
- [ ] **Step 5: Commit** `git commit -m "feat: add go-lambda stack"`

---

### Task 9: `aws-lambda-api` architecture

**Files:**
- Create: `fragments/infra/architecture/aws-lambda-api/{ecr.tf,iam.tf,lambda.tf,api.tf,domain.tf,variables.tf,config/{{ENV}}.tfvars}`, `fragments/makefile/deploy/aws-lambda-api/{main.mk,context.md,scripts/deploy-lambda.sh}`
- Modify: `manifest.yml` (architecture; add `aws-lambda-api` to `node-lambda` and `go-lambda`)
- Test: `internal/render/compose_test.go`

**Interfaces:**
- Consumes: Task 7 `ecr.tf`/`iam.tf`/`lambda.tf` and `deploy-lambda.sh` (copied as duplicate files: the embed FS does not follow symlinks), Task 6 `apigw`, `apigw_lambda_integration`, `apigw_domain_integration`.
- Produces: `module.api` named `{env}-api-apigw-{project}`; routes `ANY /{proxy+}` and `ANY /`; variables `custom_domain`, `zone_name` with validation `custom_domain == "" || zone_name != ""`; output `api_endpoint`.

Manifest:

```yaml
  aws-lambda-api:
    provider: aws
    modules: [lambda_function, iam_role, apigw, apigw_lambda_integration, apigw_domain_integration]
    inputs:
      CUSTOM_DOMAIN: {optional: true}
      ZONE_NAME: {optional: true}
```

- [ ] **Step 1: Failing test** `TestAwsLambdaApiRender`: answers aws/aws-lambda-api/node-lambda/dual with prd `CUSTOM_DOMAIN=api.example.com`, `ZONE_NAME=example.com`; assert `infra/api.tf`, `infra/domain.tf`, `infra/modules/apigw/api.tf`; prd tfvars contains both values; no `infra/schedule.tf`.
- [ ] **Step 2: Run, see fail.**
- [ ] **Step 3: Implement** per the spec's `aws-lambda-api` section. Root route: an `aws_apigatewayv2_route` for `ANY /` with `target = "integrations/${module.api_lambda_integration.integration.id}"`. Calling the module twice would create two `aws_lambda_permission` with the same `statement_id`. `domain.tf`: `data "aws_route53_zone"`, `aws_acm_certificate` (DNS), validation records, `aws_acm_certificate_validation`, `module "api_domain"`, all `count = var.custom_domain == "" ? 0 : 1`. `context.md`: the API, the routes, the two inputs and that the zone must already exist in Route53.
- [ ] **Step 4: Verify.** `go test ./... && go run . validate && go test -tags combos ./internal/render -run 'TestCombos/.*/aws-lambda-api' -v`. Also render once with `CUSTOM_DOMAIN`/`ZONE_NAME` set and run `terraform validate` there (the combos test renders them empty).
- [ ] **Step 5: Commit** `git commit -m "feat: add aws-lambda-api architecture"`

---

### Task 10: `aws-s3-cloudfront` architecture on `astro`

**Files:**
- Create: `fragments/infra/architecture/aws-s3-cloudfront/{site.tf,rewrite.tf,certificate.tf,variables.tf,config/{{ENV}}.tfvars}`, `fragments/makefile/deploy/aws-s3-cloudfront/{main.mk,context.md,scripts/deploy-s3.sh}`
- Modify: `manifest.yml` (architecture; `astro.architectures` adds it), `fragments/stacks/astro/context.md`, `fragments/makefile/deploy/cloudflare-pages/` gains `context.md` with the Pages deploy detail moved out of the astro stack doc
- Test: `internal/render/compose_test.go`

**Interfaces:**
- Consumes: Task 6 `cloudfront_s3_origin` with `cloudfront_comment` and `cloudfront_function_associations`.
- Produces: bucket `{env}-web-bucket-{project}`, distribution comment `{env}-web-cdn-{project}`, CloudFront Function `{env}-web-cffunc-{project}`; `scripts/deploy-s3.sh` reading `ENV`, `PROJECT`, `DIST`.

Manifest inputs as `aws-lambda-api` (`CUSTOM_DOMAIN`, `ZONE_NAME`, both optional), `modules: [cloudfront_s3_origin]`.

- [ ] **Step 1: Failing test** `TestS3CloudfrontRender`: answers aws/aws-s3-cloudfront/astro/single; files `infra/site.tf`, `infra/rewrite.tf`, `infra/certificate.tf`, `scripts/deploy-s3.sh`; Makefile contains `DIST ?= dist`; `AGENTS.md` does not contain `Cloudflare Pages`.
- [ ] **Step 2: Run, see fail.**
- [ ] **Step 3: Implement** per the spec's `aws-s3-cloudfront` section. `rewrite.tf`: `aws_cloudfront_function` (`cloudfront-js-2.0`) that rewrites a URI ending in `/` to `uri + "index.html"` and a URI whose last segment has no `.` to `uri + "/index.html"`. Cache policy: `data "aws_cloudfront_cache_policy"` named `Managed-CachingOptimized`. `certificate.tf` declares the `us_east_1` provider alias with the same `default_tags` block as `providers.tf`. Deploy script: `aws s3 sync "$DIST/" "s3://$bucket" --delete`, distribution id via `aws cloudfront list-distributions --query "DistributionList.Items[?Comment=='$comment'].Id | [0]" --output text`, fail if the result is `None` or empty, then `aws cloudfront create-invalidation --distribution-id "$id" --paths '/*'`. Astro `context.md`: heading `# Stack: Astro`, the `deploy` bullet says the deploy target is in the architecture section.
- [ ] **Step 4: Verify.** `go test ./... && go run . validate && go test -tags combos ./internal/render -run 'TestCombos/astro' -v` (both astro architectures pass). Test the rewrite function logic: `aws cloudfront test-function` needs AWS, so instead run the function body under `node` with a small harness in the scratchpad against `/`, `/about/`, `/about`, `/a.css` and check `/index.html`, `/about/index.html`, `/about/index.html`, `/a.css`.
- [ ] **Step 5: Commit** `git commit -m "feat: add aws-s3-cloudfront architecture for astro"`

---

### Task 11: `tauri` stack and `github-release` architecture

**Files:**
- Create: `fragments/makefile/deploy/github-release/{main.mk,context.md,init.sh,workflows/deploy.yml,scripts/release-tauri.sh}`, `fragments/makefile/stack/tauri/{main.mk,init.sh}`, `fragments/stacks/tauri/{context.md,.github/actions/setup/action.yml,files/...}`
- Modify: `manifest.yml`
- Test: `internal/render/compose_test.go`

**Interfaces:**
- Consumes: Task 2 runners/release/hook, Task 3 providerless, Task 4 init parts.
- Produces: `scripts/release-tauri.sh` reading `ENV`, `TAG` (optional), `GH_TOKEN`, `GITHUB_REPOSITORY`, `TAURI_UPDATER_PUBKEY`, `TAURI_SIGNING_PRIVATE_KEY`.

Manifest:

```yaml
  github-release:
    runners: [ubuntu-latest, macos-latest]
    release: true
    github:
      variables: [TAURI_UPDATER_PUBKEY]
      secrets: [TAURI_SIGNING_PRIVATE_KEY]
```

and `tauri: {architectures: [github-release]}`.

- [ ] **Step 1: Failing tests**
  - `TestTauriRender`: answers stack tauri, architecture github-release, provider "", dual. No `infra/` paths. `4-deploy-prd.yml` contains `["ubuntu-latest", "macos-latest"]`, `contents: write`, `TAURI_SIGNING_PRIVATE_KEY: ${{ secrets.TAURI_SIGNING_PRIVATE_KEY }}`, `TAURI_UPDATER_PUBKEY: ${{ vars.TAURI_UPDATER_PUBKEY }}`, `GH_TOKEN: ${{ github.token }}`. `scripts/init.sh` contains `tauri signer generate` and `npm install`. `src-tauri/tauri.conf.json` contains `"createUpdaterArtifacts": true` and the project name.
  - `TestIconsByteExact`: for every file under `fragments/stacks/tauri/files/src-tauri/icons/`, the rendered `File.Body` equals the source bytes.
- [ ] **Step 2: Run, see fail.**
- [ ] **Step 3: Stack files** per the spec's `tauri` section, cut down from nubenube: `package.json` (`@tauri-apps/cli` only, script `tauri`), `src/index.html` (greeting, no framework), `src-tauri/Cargo.toml` (package name `{{PROJECT}}` with hyphens allowed; lib name `app_lib`; deps `tauri` 2, `tauri-plugin-updater` 2, `tauri-plugin-process` 2, `serde`, `serde_json`), `build.rs`, `src/main.rs`, `src/lib.rs` (registers updater + process plugins; on setup spawns a task that checks for an update and, if found, downloads, installs and relaunches; errors are logged, not swallowed into success), `capabilities/default.json` (core default + updater + process permissions), `tauri.conf.json` (`productName` `{{PROJECT}}`, `identifier` `dev.{{PROJECT}}.app`, `version` `0.0.0`, `frontendDist` `../src`, `bundle.createUpdaterArtifacts` true, icons list, `plugins.updater` with `"endpoints": []` and `"pubkey": ""`), `icons/` copied from nubenube's `src-tauri/icons/` (`32x32.png`, `128x128.png`, `128x128@2x.png`, `icon.icns`, `icon.ico`, `icon.png`), `.gitignore`, `scripts/linux-deps.sh` (nubenube's apt list, `sudo` only when not root). `main.mk`: `setup` = `npm ci` then `scripts/linux-deps.sh` when `uname -s` is Linux; `check` = `cargo fmt --manifest-path src-tauri/Cargo.toml --check` and `cargo clippy --manifest-path src-tauri/Cargo.toml -- -D warnings`; `test` = `cargo test --manifest-path src-tauri/Cargo.toml`; `build` = `npx tauri build --no-bundle`. Stack `init.sh`: `[ -f package-lock.json ] || npm install`. Setup action per spec. `context.md` per spec.
- [ ] **Step 4: Architecture files.** `main.mk`: `deploy: ## Release to ENV` → `ENV=$(ENV) scripts/release-tauri.sh`. `workflows/deploy.yml`: the `🚀 Deploy` step running `make deploy ENV={{ENV}}` with the four env entries asserted above. `init.sh`: generate `~/.tauri/{{PROJECT}}.key` with `npx tauri signer generate --ci -w` when absent, then `export TAURI_UPDATER_PUBKEY="$(cat ~/.tauri/{{PROJECT}}.key.pub)"` and `export TAURI_SIGNING_PRIVATE_KEY="$(cat ~/.tauri/{{PROJECT}}.key)"`. `release-tauri.sh` implements the spec's four steps: fail early naming the missing variable when either key env is empty; version from `TAG` or `git describe --tags --exact-match`, `v` stripped; `--config` JSON built with `jq -n` carrying `version`, `plugins.updater.endpoints` and `plugins.updater.pubkey`; Linux `--bundles deb,rpm`, macOS `--target aarch64-apple-darwin`; `gh release create … --prerelease` when `ENV` is `preprod`; upload with `--clobber`; `latest.json` merge with `jq` using exactly the platform keys the spec lists. `context.md` per spec, including that macOS builds are unsigned.
- [ ] **Step 5: Verify**
  - `go test ./... && go run . validate && go test -tags combos ./internal/render -run 'TestCombos/tauri' -v`
  - Render to the scratchpad and run `npm install && make setup check test build` (Linux). Expected: PASS.
  - Check the `latest.json` merge: copy the script's `jq` expression into a scratchpad shell, run it on the empty starting manifest with the Linux entries, then on that output with the macOS entries. Expected: all five platform keys present, `version` unchanged.
- [ ] **Step 6: Commit** `git commit -m "feat: add tauri stack and github-release architecture"`

---

### Task 12: Final verification

- [ ] **Step 1:** `make ci` in this repo. Expected: PASS.
- [ ] **Step 2:** `go test -tags combos ./internal/render -run TestCombos -v`. Expected: every subtest PASS. Paste the summary into the report.
- [ ] **Step 3:** For one rendered AWS project, run `make init` with no terminal and no env (`make init </dev/null`) in a dir with no GitHub remote: expect exit non-zero with the `gh repo create` message.
- [ ] **Step 4:** Ask the user before creating anything on GitHub. With approval, create a throwaway private repo, run `make init` with values from env in a rendered project pointing at it, re-run and confirm nothing is set the second time, then delete the repo (`gh repo delete --yes`).
- [ ] **Step 5:** Report: what was run and its output, and state plainly that no real AWS apply and no real GitHub release were performed.
