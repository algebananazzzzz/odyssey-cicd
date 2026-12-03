package render

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeGh answers only the gh calls init.sh is specified to make, and logs
// every write with its argv and stdin so tests can see where values went.
const fakeGh = `#!/usr/bin/env bash
set -euo pipefail
case "$*" in
  "auth status") exit 0 ;;
  "repo view --json nameWithOwner --jq .nameWithOwner")
    [ "${FAKE_NO_REPO:-}" = 1 ] && exit 1
    echo acme/web ;;
  "api repos/acme/web --jq .owner.type") echo "${FAKE_OWNER_TYPE:-Organization}" ;;
  "variable list --json name --jq .[].name") printf '%s\n' ${FAKE_VARS:-} ;;
  "api repos/acme/web/actions/organization-variables --paginate --jq .variables[].name") printf '%s\n' ${FAKE_ORG_VARS:-} ;;
  "api -X PUT repos/acme/web/environments/"*" --silent") exit 0 ;;
  "secret list --env "*" --json name --jq .[].name")
    var="FAKE_SECRETS_$4"; printf '%s\n' ${!var:-} ;;
  "variable set "*) echo "var $3 $5" >> "$FAKE_LOG" ;;
  "secret set "*) echo "secret $5 $3 argv=[$*] stdin=$(cat)" >> "$FAKE_LOG" ;;
  *) echo "fake gh: unexpected call: $*" >&2; exit 99 ;;
esac
`

type initRun struct {
	out  string
	code int
	log  string
}

// runInit renders an aws/aws-ecs/go-service dual project and runs its
// scripts/init.sh against the fake gh, with no terminal on stdin.
func runInit(t *testing.T, env ...string) initRun {
	t.Helper()
	dir := t.TempDir()
	p := testBuild(t, awsAnswers())
	if err := p.Apply(dir, nil); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(fakeGh), 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(t.TempDir(), "gh.log")
	if err := os.WriteFile(logPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", filepath.Join(dir, "scripts/init.sh"))
	cmd.Stdin = bytes.NewReader(nil)
	cmd.Env = append([]string{"PATH=" + bin + ":" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "FAKE_LOG=" + logPath}, env...)
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(logPath)
	return initRun{out: string(out), code: code, log: string(log)}
}

func TestInitNoTTYListsMissing(t *testing.T) {
	r := runInit(t)
	if r.code != 1 {
		t.Fatalf("exit %d, want 1:\n%s", r.code, r.out)
	}
	for _, want := range []string{"STATE_BUCKET", "AWS_REGION", "PRD_AWS_ROLE_ARN", "PREPROD_AWS_ROLE_ARN"} {
		if !strings.Contains(r.out, want) {
			t.Fatalf("output missing %q:\n%s", want, r.out)
		}
	}
	if r.log != "" {
		t.Fatalf("something was set with no values:\n%s", r.log)
	}
}

func TestInitSetsFromEnv(t *testing.T) {
	r := runInit(t, "STATE_BUCKET=b", "AWS_REGION=r", "PREPROD_AWS_ROLE_ARN=pre", "AWS_ROLE_ARN=shared")
	if r.code != 0 {
		t.Fatalf("exit %d:\n%s", r.code, r.out)
	}
	for _, want := range []string{"var STATE_BUCKET b", "var AWS_REGION r", "secret preprod AWS_ROLE_ARN", "stdin=pre", "secret prd AWS_ROLE_ARN"} {
		if !strings.Contains(r.log, want) {
			t.Fatalf("log missing %q:\n%s", want, r.log)
		}
	}
	if !strings.Contains(r.log, "stdin=shared") {
		t.Fatalf("prd secret did not fall back to AWS_ROLE_ARN:\n%s", r.log)
	}
}

func TestInitSecretsViaStdin(t *testing.T) {
	r := runInit(t, "STATE_BUCKET=b", "AWS_REGION=r", "PREPROD_AWS_ROLE_ARN=pre-secret", "PRD_AWS_ROLE_ARN=prd-secret")
	for _, line := range strings.Split(strings.TrimSpace(r.log), "\n") {
		if !strings.HasPrefix(line, "secret ") {
			continue
		}
		argv, _, _ := strings.Cut(strings.SplitN(line, "argv=", 2)[1], " stdin=")
		if strings.Contains(argv, "secret]") || strings.Contains(argv, "-secret") {
			t.Fatalf("secret value on the command line: %s", line)
		}
	}
	if strings.Count(r.log, "stdin=p") != 2 {
		t.Fatalf("want both env secrets set from stdin:\n%s", r.log)
	}
}

func TestInitSkipsWhatIsSet(t *testing.T) {
	r := runInit(t, "FAKE_VARS=AWS_REGION", "FAKE_ORG_VARS=STATE_BUCKET", "FAKE_SECRETS_preprod=AWS_ROLE_ARN", "FAKE_SECRETS_prd=AWS_ROLE_ARN")
	if r.code != 0 || r.log != "" {
		t.Fatalf("exit %d, log %q:\n%s", r.code, r.log, r.out)
	}
	if strings.Contains(r.out, "unset") {
		t.Fatalf("report shows unset names:\n%s", r.out)
	}
}

func TestInitUserOwnedRepoSkipsOrgVariables(t *testing.T) {
	r := runInit(t, "FAKE_OWNER_TYPE=User", "FAKE_VARS=AWS_REGION STATE_BUCKET", "FAKE_SECRETS_preprod=AWS_ROLE_ARN", "FAKE_SECRETS_prd=AWS_ROLE_ARN")
	if r.code != 0 {
		t.Fatalf("exit %d:\n%s", r.code, r.out)
	}
}

func TestInitNoRepo(t *testing.T) {
	r := runInit(t, "FAKE_NO_REPO=1")
	if r.code == 0 || !strings.Contains(r.out, "gh repo create") {
		t.Fatalf("exit %d:\n%s", r.code, r.out)
	}
}
