# New architectures: Lambda, Lambda + API, S3 + CloudFront, Tauri desktop

## Intent

Odyssey covers Cloudflare Workers, Cloudflare Pages and ECS today. The author's existing projects also run as container Lambdas (KaiwenCreamBot, KaboomCareers), Lambdas behind API Gateway, static sites on CloudFront, and a Tauri desktop app (nubenube). Each of those was hand-built with its own workflows. This change folds them into odyssey so a new project of any of those shapes starts from `odyssey-cli new` with the same CI/CD contract as the existing stacks.

Generated projects start from something trivially small: a handler, page or window that proves the pipeline end to end. Nothing project-specific (Telegram, DynamoDB, nubenube's focus engine) comes along. "hello world" is illustrative; the builder picks the text.

## Goals

- Architectures `aws-lambda`, `aws-lambda-api`, `aws-s3-cloudfront`, `github-release`.
- Stacks `node-lambda`, `go-lambda`, `tauri`; `astro` gains `aws-s3-cloudfront`.
- Shared Terraform modules maintained once in this repo and copied into generated projects that need them.
- Providerless architectures: `github-release` has no cloud, no Terraform, no `infra/`.
- Optional EventBridge schedule on `aws-lambda`; optional custom domain on `aws-lambda-api` and `aws-s3-cloudfront`.
- Tauri releases for Linux (deb, rpm) and macOS (arm64) with the in-app auto-updater.
- A `make init` target in every generated project that runs one-time local steps and configures GitHub variables and secrets, run by odyssey or by the person, safe to re-run.

## Non-goals

- VPC. It is org-wide infrastructure and gets its own design.
- Zip-packaged Lambdas. Container only, matching KaiwenCreamBot.
- A git submodule pointing at `terraform-modules`. Modules are copied, not linked.
- Windows builds, macOS code signing / notarization, nubenube's rolling beta updater channel.

## Anti-goals

- Workflows that name a tool. Every step stays `make check` / `make test` / `make build` / `make deploy ENV=…`. No `tauri-action`, no inline `docker build` in YAML.
- Per-stack copies of workflow files. Variation lives in the manifest, the Makefile and `scripts/`.
- Version-bump commits pushed back to `main`. Versions come from tags.
- Stable desktop releases shipping without a deliberate prd dispatch in `dual`.

## Approaches considered

1. **Modules folder in odyssey, copied into generated `infra/modules/` (picked).** Closest to KaiwenCreamBot. Lambda and Lambda + API share the `lambda_function` module at template-authoring time. Costs: the "no `modules/`" rule in `fragments/infra/context.md` changes, and generated projects carry module plumbing.
2. Shared flat `.tf` "parts" listed per architecture, copied flat into `infra/`. Keeps generated output flat; rejected in favor of 1.
3. One `aws-lambda` architecture with API and schedule as tfvars switches. No engine change; rejected because it hides Lambda + API as a setting and every project carries unused files.

## Engine and manifest

### `modules`

New `Spec` field `Modules []string \`yaml:"modules,omitempty"\``, used on architectures.

- Fragments live in `fragments/infra/modules/<name>/`.
- `compose.infra()` copies each listed module dir to `infra/modules/<name>/` verbatim through the normal `emit` path (token substitution included; modules carry no tokens).
- `validate.references` fails when a listed module dir does not exist. Unlisted module dirs are fine.
- `infra-check` already runs `terraform init -backend=false`, which resolves local `./modules/…` sources; no Makefile change.

Rewrite the `fragments/infra/context.md` rule: drop "no `modules/`"; state that modules live only in `infra/modules/`, arrive from odyssey at generate time, and belong to the project afterwards (edit them in place, no upstream sync). Resources the app adds later still go in flat subject files.

### Modules to port

From `terraform-modules` `main` (not KaiwenCreamBot's pinned `a88b39a`, which predates the CloudFront bucket fix `a41a50e`):

`lambda_function`, `iam_role`, `apigw`, `apigw_lambda_integration`, `apigw_domain_integration`, `cloudfront_s3_origin`.

Port as they are, with these edits only: each module's `terraform.tf` constraint moves to `aws >= 6.0` to match the provider fragment (`~> 6.0`, `required_version >= 1.14`); drop each module's `README.md` (terraform-docs output for the old repo); add a `comment` input to `cloudfront_s3_origin` so the deploy script can find the distribution by name (see below). Run `terraform fmt` on the result.

### Providerless architectures

`Spec.Provider` is already `omitempty` and `compose` already skips infra, the infra Makefile part and `infra/context.md` when `Answers.Provider == ""` (`TestNoProviderDeletesInfraMarkers` covers the workflow side). What breaks today:

- `validate.references` rejects an architecture whose provider is not declared. Allow an empty provider.
- `cli/headless.go` treats an empty `a.Provider` as unanswered and lists `--provider` as missing. Once the architecture is known and its spec has no provider, the provider is answered (empty). The `find` card, the wizard and `Report` must render "none" instead of prompting. `--provider` alone cannot select a providerless architecture; selecting by stack or architecture can.

### `runners`

New `Spec` field `Runners []string \`yaml:"runners,omitempty"\``, on architectures. Default `[ubuntu-latest]` when empty.

The deploy jobs in `workflows/deploy/{single,dual}/*.yml` change from `runs-on: ubuntu-latest` to:

```yaml
    strategy:
      max-parallel: 1
      fail-fast: true
      matrix:
        runner: {{RUNNERS}}
    runs-on: ${{ matrix.runner }}
```

`{{RUNNERS}}` is a new engine variable rendered like `{{ENV_LIST}}` (a JSON-style list). `max-parallel: 1` is always on: with one runner it is a no-op, and for Tauri it serializes the `latest.json` read-modify-write. The `tag` and `promote` jobs stay on `ubuntu-latest`; `promote` keeps `needs: [tag, deploy]`, which with a matrix waits for every runner. Add `RUNNERS` to `validate.engineVars`.

### Deploy job permissions

The deploy job has `contents: read`. `github-release` uploads release assets, which needs `contents: write`. New engine variable `{{DEPLOY_CONTENTS}}`, `write` when the architecture declares `release: true` (new bool field on `Spec`), `read` otherwise. Only the deploy jobs use it.

## `aws-lambda`

Manifest:

```yaml
aws-lambda:
  provider: aws
  modules: [lambda_function, iam_role]
  inputs:
    SCHEDULE: {optional: true}
```

Infra files (`fragments/infra/architecture/aws-lambda/`), built from KaiwenCreamBot's shape:

- `ecr.tf`: ECR repo `{env}-app-ecr-{project}`, `IMMUTABLE`, scan on push, the same untagged-expiry lifecycle policy as `aws-ecs`. A `null_resource` pushes a placeholder image tagged `placeholder` on first apply so the function can be created before the first real deploy. It runs inside the deploy job, which has AWS credentials and Docker. Use `data.aws_region.current` instead of KaiwenCreamBot's `var.region`. KaiwenCreamBot's alpine placeholder is enough for function creation; build it with `--platform linux/amd64` to match the function. `make deploy` replaces it in the same job. Adds `hashicorp/null` to the required providers: put that `terraform { required_providers }` block in `ecr.tf`, since `providers.tf` belongs to the provider layer.
- `iam.tf`: `module "execution_role"` from `iam_role`, name `{env}-app-iamrole-{project}-lambda`, `AWSLambdaBasicExecutionRole` attached.
- `lambda.tf`: `module "lambda_function"`, name `{env}-app-func-{project}`, `image_uri = "<repo>:placeholder"`, `ignore_deployment_package_changes = true`, `depends_on` the placeholder push. Timeout and memory are architecture variables with KaiwenCreamBot's values as defaults (30 s, 1024 MB).
- `schedule.tf`: EventBridge Scheduler group, schedule, and its role, from KaiwenCreamBot's `eventbridge-scheduler.tf`, all `count = var.schedule_expression == "" ? 0 : 1`. Names `{env}-app-schedule-{project}`, `{env}-app-schedulegrp-{project}`, `{env}-app-iamrole-{project}-scheduler`. Timezone is a variable defaulting to `Asia/Singapore`.
- `variables.tf`: `schedule_expression` (string), `schedule_timezone`, `lambda_timeout`, `lambda_memory_size`.
- `config/{{ENV}}.tfvars`: `schedule_expression = "{{SCHEDULE}}"`. Empty means no schedule.

Naming uses the `app` layer, matching `aws-ecs`.

Deploy (`fragments/makefile/deploy/aws-lambda/`): `main.mk` runs `ENV=$(ENV) PROJECT={{PROJECT}} scripts/deploy-lambda.sh`. The script mirrors `deploy-ecs.sh`: derive registry from caller identity and region, log in, `docker build` (with `--platform linux/amd64` to match the function's architecture), push `:$TAG`, `aws lambda update-function-code --image-uri`, then `aws lambda wait function-updated`. Function and repo names derive from `ENV` and `PROJECT`; nothing env-specific is committed. `context.md` documents the contract, as `aws-ecs/context.md` does.

## `aws-lambda-api`

```yaml
aws-lambda-api:
  provider: aws
  modules: [lambda_function, iam_role, apigw, apigw_lambda_integration, apigw_domain_integration]
  inputs:
    CUSTOM_DOMAIN: {optional: true}
    ZONE_NAME: {optional: true}
```

Infra: the same `ecr.tf`, `iam.tf`, `lambda.tf` as `aws-lambda` (duplicated fragment files; they are thin because the logic is in the modules), no schedule, plus:

- `api.tf`: `module "api"` (`apigw`) named `{env}-api-apigw-{project}`, and `module "api_lambda_integration"` routing `ANY /{proxy+}` to the function. Also route `ANY /` (the module's `integration_path` covers one path, so call it twice, or add the root route directly).
- `domain.tf`: when `custom_domain != ""`: look up the Route53 zone by `zone_name`, an ACM certificate for `custom_domain` with DNS validation records in that zone, `aws_acm_certificate_validation`, and `module "api_domain"` (`apigw_domain_integration`) with the validated cert ARN and the zone id. All counted on `custom_domain != ""`; a variable validation requires `zone_name` when `custom_domain` is set.
- An output `api_endpoint` is useful to the person but not required by the deploy.

`ZONE_NAME` is a per-environment input rather than a provider-level GitHub variable as first discussed: a provider variable would make every AWS project, ECS included, set it.

Deploy: identical to `aws-lambda` (same script, same `main.mk`).

## `aws-s3-cloudfront`

```yaml
aws-s3-cloudfront:
  provider: aws
  modules: [cloudfront_s3_origin]
  inputs:
    CUSTOM_DOMAIN: {optional: true}
    ZONE_NAME: {optional: true}
```

Infra:

- `site.tf`: `module "site"` (`cloudfront_s3_origin`) with a new bucket `{env}-web-bucket-{project}`, distribution `comment = "{env}-web-cdn-{project}"`, `default_root_object = "index.html"`, the managed `CachingOptimized` policy, `redirect-to-https`. Aliases, viewer certificate and Route53 records only when `custom_domain != ""`.
- `rewrite.tf`: a CloudFront Function on viewer-request that appends `index.html` to paths ending in `/` or without an extension. Astro emits `about/index.html`, and an S3 REST origin behind OAC does not resolve directory indexes. The module has no function association input; add one (`function_associations`, list) to the ported module.
- `certificate.tf`: CloudFront only accepts us-east-1 certificates. Declares `provider "aws" { alias = "us_east_1", region = "us-east-1" }` with the same `default_tags` as `providers.tf`, the ACM certificate in that region, DNS validation in the zone, all counted on `custom_domain != ""`.
- `variables.tf` and `config/{{ENV}}.tfvars` as for `aws-lambda-api`.

Deploy: `main.mk` with `DIST ?= dist` (as `cloudflare-pages`) runs `scripts/deploy-s3.sh`: `aws s3 sync $(DIST)/ s3://{env}-web-bucket-{project} --delete`, then find the distribution id by comment (`aws cloudfront list-distributions --query`) and `create-invalidation --paths '/*'`.

`astro` gains `aws-s3-cloudfront` in its `architectures`. Its `context.md` heading and `deploy` bullet stop naming Cloudflare Pages; the deploy detail moves to each architecture's `context.md`, which is already concatenated into `AGENTS.md`.

## Stacks

All three ship working starter code under `fragments/stacks/<stack>/files/` plus `.github/actions/setup/action.yml`, `fragments/makefile/stack/<stack>/main.mk` and `context.md`, like the existing stacks.

Steps that cannot ship as files (lockfiles, the Tauri updater key) go in the stack's or architecture's `init.sh` part; see `make init` below.

### `node-lambda`

Files: `package.json` (typescript, vitest, esbuild, prettier, eslint, `@types/aws-lambda`), `tsconfig.json`, `src/index.ts` exporting `handler` that returns `{ statusCode: 200, body: "<greeting>" }`, `src/index.test.ts` asserting that response, `Dockerfile` (build on `node:22`, run on `public.ecr.aws/lambda/nodejs:22`, `CMD ["index.handler"]`, following KaiwenCreamBot's two-stage file). Targets as `node-puppeteer`: `setup` = `npm ci`, `check` = prettier + eslint + `tsc --noEmit`, `test` = vitest, `build` = esbuild bundle to `dist/`.

`init.sh` part: `npm install` when `package-lock.json` is missing (`npm ci` and the Dockerfile need it).

Architectures: `[aws-lambda, aws-lambda-api]`. The same response shape serves API Gateway and is ignored by a scheduled invoke.

### `go-lambda`

Files: `go.mod` (`module {{PROJECT}}`, requires `github.com/aws/aws-lambda-go`), `main.go` at the repo root with `lambda.Start(handler)` returning `events.APIGatewayV2HTTPResponse{StatusCode: 200, Body: …}`, a unit test on `handler`, `Dockerfile` (build on `golang`, `CGO_ENABLED=0 GOOS=linux GOARCH=amd64`, binary `main` run as the entrypoint on `public.ecr.aws/lambda/provided:al2023`, per AWS's Go container pattern). Targets as `go-service`, except `build` compiles the root package. The entrypoint sits at the root, not `cmd/{{PROJECT}}/`, because the renderer substitutes tokens in file bodies but not in paths (only `{{ENV}}` is expanded in paths, by `perEnv`).

`init.sh` part: `go mod tidy` when `go.sum` is missing.

Architectures: `[aws-lambda, aws-lambda-api]`.

### `tauri`

Modelled on nubenube's `src-tauri/` and Makefile, cut down.

Files:

- `package.json` with `@tauri-apps/cli` only. No bundler, no framework: `src/index.html` (+ optional `src/main.js`) is the whole frontend, `frontendDist: "../src"`.
- `src-tauri/Cargo.toml` (tauri 2, `tauri-plugin-updater`, `tauri-plugin-process` for relaunch), `build.rs`, `src/main.rs` + `src/lib.rs` (builder with the updater plugin; check for an update on start and install it), `capabilities/default.json`, `tauri.conf.json`, `icons/` (copy nubenube's generated set or generate a neutral one with `tauri icon`; these are binary files and must pass through the renderer byte-for-byte; confirm `emit` does that).
- `tauri.conf.json`: `productName` and `identifier` from `{{PROJECT}}`, `bundle.createUpdaterArtifacts: true`, `plugins.updater` with empty `endpoints` and `pubkey`. Both are unknown at render time (no repo exists yet) and both arrive at release time: `release-tauri.sh` merges them through `tauri build --config`, the endpoint from `$GITHUB_REPOSITORY` (`https://github.com/$GITHUB_REPOSITORY/releases/latest/download/latest.json`) and the public key from the GitHub variable `TAURI_UPDATER_PUBKEY`. Nothing in the repo needs filling in after generation.
- `scripts/linux-deps.sh`: nubenube's apt package list.

Makefile: `setup` = `npm ci` (+ `scripts/linux-deps.sh` on Linux), `check` = `cargo fmt --check` + `cargo clippy -- -D warnings`, `test` = `cargo test`, `build` = `tauri build --no-bundle` (CI compile check without packaging). `deploy` comes from the architecture.

Setup action: setup-node, `dtolnay/rust-toolchain@stable` (with `aarch64-apple-darwin` target on macOS), `Swatinem/rust-cache` on `src-tauri`, then `make setup`.

`init.sh` part (stack): `npm install` when `package-lock.json` is missing. The updater key belongs to the `github-release` architecture's part, below.

`release-tauri.sh` fails early with a clear message when `TAURI_UPDATER_PUBKEY` or `TAURI_SIGNING_PRIVATE_KEY` is empty, instead of producing a release the updater cannot verify.

### `github-release` (architecture)

```yaml
github-release:
  runners: [ubuntu-latest, macos-latest]
  release: true
  github:
    variables: [TAURI_UPDATER_PUBKEY]
    secrets: [TAURI_SIGNING_PRIVATE_KEY]
```

No `provider`, no `modules`, no infra. The key is passwordless, so there is no password secret; Tauri only reads `TAURI_SIGNING_PRIVATE_KEY_PASSWORD` when it is set.

`init.sh` part (architecture): when `~/.tauri/{{PROJECT}}.key` does not exist, `npx tauri signer generate --ci -w ~/.tauri/{{PROJECT}}.key`. Then export `TAURI_UPDATER_PUBKEY` and `TAURI_SIGNING_PRIVATE_KEY` from the key files, so the GitHub section of `make init` (below) picks them up from the environment without prompting. The key pair never enters the repo.

The release script needs those values plus `GH_TOKEN` as env. The deploy workflows already wrap the deploy step in a `# >>> deploy` marker that `workflows()` keeps verbatim (`fillMarker(text, "deploy", "", true)`). Make that a real hook, mirroring how providers fill `# >>> infra`: when `makefile/deploy/<architecture>/workflows/deploy.yml` exists, its body replaces the marker; otherwise the default `make deploy` step stays. `github-release` ships that file: the `make deploy ENV={{ENV}}` step with `env:` for `GH_TOKEN: ${{ github.token }}`, the variable and the secret. `validate.ownerOf` already maps `makefile/deploy/<arch>/…` to the architecture and `allowsCustomVars` already accepts `/workflows/*.yml`, so the declared-and-referenced check works unchanged.

Versioning: the tag is the version. `release-tauri.sh` reads `TAG` (prd sets it from `github.ref_name`; preprod checks out the tag, so fall back to `git describe --tags --exact-match`), strips the `v`, and passes `--config '{"version":"X.Y.Z[-beta]"}'` to `tauri build`. `Cargo.toml`, `package.json` and `tauri.conf.json` keep a placeholder version; nothing is committed back.

Environments: preprod publishes the `vX.Y.Z-beta` tag as a GitHub pre-release; prd publishes `vX.Y.Z` as a full release, which moves `releases/latest` and therefore the updater. In `single`, prd only.

`scripts/release-tauri.sh` per runner:

1. Build this platform's bundles: Linux `--bundles deb,rpm`, macOS `--target aarch64-apple-darwin` (app, dmg, updater `.app.tar.gz`). Signing env vars produce `.sig` files.
2. `gh release view "$TAG" || gh release create "$TAG" --title … --notes … [--prerelease]`.
3. `gh release upload "$TAG" <bundles and .sig files> --clobber`.
4. Download `latest.json` from the release if present, else start `{version, notes, pub_date, platforms: {}}`. Add this platform's keys, then upload with `--clobber`. Match the key set nubenube's `tauri-action` releases publish (checked on its v1.2.1 release): `linux-x86_64`, `linux-x86_64-deb`, `linux-x86_64-rpm` (the first two point at the `.deb`), `darwin-aarch64`, `darwin-aarch64-app` (both the `.app.tar.gz`). Each entry is `{signature: <contents of .sig>, url: <asset download url>}`.

`max-parallel: 1` from the `runners` matrix keeps step 4 race-free.

`context.md` documents the release flow, the secrets, and that macOS builds are unsigned.

## `make init`

Replaces the manifest `bootstrap` field and the `gh … set` checklist that `odyssey-cli new` prints. One idempotent target in every generated project that does the one-time local steps and configures GitHub. Odyssey runs it; the person re-runs it whenever they want to check or fix configuration.

Not `make setup`: every CI job runs `make setup` through the stack's setup action, so `setup` must stay non-interactive and must not need `gh` auth.

### Composition

`scripts/init.sh` is assembled like the Makefile, by plain concatenation, in this order:

1. `fragments/makefile/init/base.sh`: shebang, `set -euo pipefail`, helpers.
2. `fragments/makefile/stack/<stack>/init.sh` if present: local steps.
3. `fragments/makefile/deploy/<architecture>/init.sh` if present: local steps.
4. `fragments/makefile/init/github.sh`: the GitHub section.

`base.mk` gains `init: ## One-time setup + GitHub configuration` running `scripts/init.sh`. Every local step is guarded by a file-exists check, so re-running changes nothing that is already in place.

New engine variables, added to `validate.engineVars`: `{{GITHUB_VARIABLES}}` and `{{GITHUB_SECRETS}}` (space-separated names from the same merged provider + architecture + stack lists `metadata()` builds today) and `{{ENVS}}` (space-separated environment names). The GitHub section reads them as bash arrays: `variables=({{GITHUB_VARIABLES}})`.

### GitHub section

- Requires `gh` and `gh auth status`; fails with a message naming the missing piece. No silent skip.
- Requires the repo to exist (`gh repo view`). If it does not, it fails saying to create it (`gh repo create`) and re-run. Creating the repo is not part of this change.
- Variables, repo scope: a name counts as set if `gh variable list` or the repo's inherited org variables (`gh api repos/{owner}/{repo}/actions/organization-variables`) has it. Org-shaped values such as `STATE_BUCKET` are often set once at org level.
- Secrets, per GitHub environment, as `infra/context.md` requires: for each env in `{{ENVS}}`, create the environment if missing (`gh api -X PUT repos/{owner}/{repo}/environments/<env>`), then a secret counts as set if `gh secret list --env <env>` has it.
- Value source for anything unset, first match wins: env var `<ENV>_<NAME>` for secrets (e.g. `PRD_AWS_ROLE_ARN`), env var `<NAME>`, then a prompt if stdin is a terminal. Secrets are piped to `gh secret set --env <env>` on stdin, never on the command line; prompts for secrets do not echo.
- No terminal and still unset: print every missing name with the env var that would supply it, exit 1. It never blocks on a prompt in CI or under an agent.
- Ends by printing a table of names and set/unset per scope.

### CLI changes

- Remove `types.Bootstrap`, `Spec.Bootstrap`, `Plan.Bootstrap`, `PrintBootstrap`, `RunBootstrap` and their tests.
- Rename `--bootstrap` to `--init`: after apply, run `make init` in the new directory with the CLI's stdin/stdout attached (interactive in a terminal, env-driven otherwise). Without the flag, print `next: cd <dir> && make init` instead of the current checklist. The TUI wizard asks whether to run it now.
- `make init` is skipped for the TUI/headless `plan only` path, as apply is.
- Update `skills/odyssey/SKILL.md` (`--bootstrap` row, the "read AGENTS.md for bootstrap commands" step, the "Configure GitHub" step) and the `README.md` usage block.
- The four existing stacks keep their bootstrap prose in `context.md` and get no `init.sh` part. Their scaffolders (`create-next-app`, `create-astro`, `create-cloudflare`, `npm init`) expect an empty directory, and `make init` runs in a populated one. Moving them is a follow-up.

## Observed in passing

nubenube's stable releases stopped at v1.2.1: tags `v1.2.3` through `v1.4.0` exist but have no release. Its preprod workflow pushes the stable tag with `GITHUB_TOKEN`, and tag pushes made with `GITHUB_TOKEN` do not trigger workflows, so `4-prd-release.yml` never runs. Odyssey's `dual` flow already treats prd as a dispatch, so the new stack does not inherit this. Not fixed here.

## Verification

- Go unit tests for: module copying (listed modules land in `infra/modules/`, unlisted do not), `validate` rejecting a missing module dir, providerless architectures passing `validate` and headless resolution, `{{RUNNERS}}` and `{{DEPLOY_CONTENTS}}` rendering.
- Render every new stack × architecture × shape combination into a temp dir and run, per result: `make help`; `terraform -chdir=infra fmt -check -recursive && terraform -chdir=infra init -backend=false && terraform -chdir=infra validate` where infra exists; `actionlint` (or at least YAML parse) on `.github/workflows/`; `bash -n` on scripts.
- For each stack, run `make init` with no terminal and no env: it must exit 1 and list every missing name (proves non-interactive mode never blocks). Then run the local steps and `make setup check test build` in the rendered project (Tauri on Linux at least).
- `scripts/init.sh` GitHub section against a throwaway private repo: set values from env, re-run, confirm nothing is re-set and the table shows all set. Delete the repo afterwards.
- `go run . validate` passes.

A real AWS apply and a real GitHub release are out of scope for this change's verification; say so when reporting.

## Left to the builder

Marked above as builder's call: the root `ANY /` route, icon source. Also: exact Lambda/Node/Go/Tauri dependency versions (latest stable at build time), greeting text, and whether `aws-lambda` and `aws-lambda-api` share their `ecr.tf`/`iam.tf`/`lambda.tf` fragments through a symlink or duplicated files (the embed FS does not follow symlinks; duplicated is the safe default).
