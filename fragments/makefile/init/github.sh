
command -v gh >/dev/null || { echo "make init needs the GitHub CLI (gh); install it and re-run" >&2; exit 1; }
gh auth status >/dev/null 2>&1 || { echo "gh is not logged in; run gh auth login and re-run" >&2; exit 1; }
if ! repo="$(gh repo view --json nameWithOwner --jq .nameWithOwner 2>/dev/null)"; then
  echo "no GitHub repo for this checkout; create one with gh repo create, push, and re-run" >&2
  exit 1
fi

variables=({{GITHUB_VARIABLES}})
secrets=({{GITHUB_SECRETS}})
envs=({{ENVS}})
interactive=false
[ -t 0 ] && interactive=true
missing=()
report=()

# first_set prints the value of the first named env var that is non-empty.
first_set() {
  local name
  for name in "$@"; do
    if [ -n "${!name:-}" ]; then
      printf '%s' "${!name}"
      return 0
    fi
  done
  return 1
}

# Org-shaped values such as STATE_BUCKET are often set once on the org;
# a user-owned repo has no org variables to inherit.
have_vars="$(gh variable list --json name --jq '.[].name')"
if [ "$(gh api "repos/$repo" --jq .owner.type)" = Organization ]; then
  have_vars+=$'\n'"$(gh api "repos/$repo/actions/organization-variables" --paginate --jq '.variables[].name')"
fi

for name in ${variables[@]+"${variables[@]}"}; do
  if grep -qxF "$name" <<<"$have_vars"; then
    report+=("repo $name set")
    continue
  fi
  value="$(first_set "$name" || true)"
  if [ -z "$value" ] && $interactive; then
    read -rp "$name: " value
  fi
  if [ -z "$value" ]; then
    missing+=("repo $name (export $name)")
    report+=("repo $name unset")
    continue
  fi
  gh variable set "$name" --body "$value" >/dev/null
  report+=("repo $name set")
done

# Secrets are per GitHub environment so a preprod credential cannot reach prd.
for env in ${envs[@]+"${envs[@]}"}; do
  gh api -X PUT "repos/$repo/environments/$env" --silent
  have_secrets="$(gh secret list --env "$env" --json name --jq '.[].name')"
  prefix="$(tr '[:lower:]-' '[:upper:]_' <<<"$env")"
  for name in ${secrets[@]+"${secrets[@]}"}; do
    if grep -qxF "$name" <<<"$have_secrets"; then
      report+=("$env $name set")
      continue
    fi
    value="$(first_set "${prefix}_$name" "$name" || true)"
    if [ -z "$value" ] && $interactive; then
      read -rsp "$name for $env: " value
      echo >&2
    fi
    if [ -z "$value" ]; then
      missing+=("$env $name (export ${prefix}_$name or $name)")
      report+=("$env $name unset")
      continue
    fi
    printf '%s' "$value" | gh secret set "$name" --env "$env" >/dev/null
    report+=("$env $name set")
  done
done

printf '\n%-10s %-36s %s\n' SCOPE NAME STATUS
for line in ${report[@]+"${report[@]}"}; do
  read -r scope name status <<<"$line"
  printf '%-10s %-36s %s\n' "$scope" "$name" "$status"
done
if [ ${#missing[@]} -gt 0 ]; then
  echo >&2
  echo "missing:" >&2
  printf '  %s\n' "${missing[@]}" >&2
  exit 1
fi
