#!/usr/bin/env bash
# Builds this machine's installers for the tag being deployed, uploads them to
# that tag's GitHub release, and adds this platform to the release's updater
# manifest (latest.json). Runners take turns, so the manifest read-modify-write
# never races.
set -euo pipefail

: "${ENV:?ENV is required}"
: "${GITHUB_REPOSITORY:?GITHUB_REPOSITORY (owner/repo) is required; Actions sets it}"
: "${TAURI_UPDATER_PUBKEY:?TAURI_UPDATER_PUBKEY is empty; run make init or set the GitHub variable}"
: "${TAURI_SIGNING_PRIVATE_KEY:?TAURI_SIGNING_PRIVATE_KEY is empty; run make init or set the secret for this environment}"
export TAURI_SIGNING_PRIVATE_KEY
# make init generates a passwordless key.
export TAURI_SIGNING_PRIVATE_KEY_PASSWORD="${TAURI_SIGNING_PRIVATE_KEY_PASSWORD-}"

TAG="${TAG:-$(git describe --tags --exact-match)}"
version="${TAG#v}"
base_url="https://github.com/$GITHUB_REPOSITORY/releases"

# The version, updater endpoint and public key are not committed; the tag and
# the repository decide them here.
config="$(jq -n --arg v "$version" --arg url "$base_url/latest/download/latest.json" --arg key "$TAURI_UPDATER_PUBKEY" \
  '{version: $v, plugins: {updater: {endpoints: [$url], pubkey: $key}}}')"

# A bundle directory left by an earlier build holds other versions' installers,
# which the globs below would pick up too.
case "$(uname -s)" in
  Linux)
    bundle=src-tauri/target/release/bundle
    rm -rf "$bundle"
    npx tauri build --bundles deb,rpm --config "$config" >&2
    deb="$(ls "$bundle"/deb/*.deb)"
    rpm="$(ls "$bundle"/rpm/*.rpm)"
    assets=("$deb" "$deb.sig" "$rpm" "$rpm.sig")
    platforms=("linux-x86_64=$deb" "linux-x86_64-deb=$deb" "linux-x86_64-rpm=$rpm")
    ;;
  Darwin)
    bundle=src-tauri/target/aarch64-apple-darwin/release/bundle
    rm -rf "$bundle"
    npx tauri build --target aarch64-apple-darwin --config "$config" >&2
    dmg="$(ls "$bundle"/dmg/*.dmg)"
    app="$(ls "$bundle"/macos/*.app.tar.gz)"
    assets=("$dmg" "$app" "$app.sig")
    platforms=("darwin-aarch64=$app" "darwin-aarch64-app=$app")
    ;;
  *)
    echo "release-tauri.sh builds on Linux and macOS only, not $(uname -s)" >&2
    exit 1
    ;;
esac

if ! gh release view "$TAG" >/dev/null 2>&1; then
  flags=(--verify-tag --title "$TAG" --notes "Release $TAG")
  [ "$ENV" = preprod ] && flags+=(--prerelease)
  gh release create "$TAG" "${flags[@]}" >&2
fi
gh release upload "$TAG" "${assets[@]}" --clobber >&2

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
if gh release view "$TAG" --json assets --jq '.assets[].name' | grep -qx latest.json; then
  gh release download "$TAG" --pattern latest.json --dir "$tmp"
else
  jq -n --arg v "$version" --arg d "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
    '{version: $v, notes: "", pub_date: $d, platforms: {}}' > "$tmp/latest.json"
fi
for entry in "${platforms[@]}"; do
  key="${entry%%=*}"
  file="${entry#*=}"
  jq --arg k "$key" --arg sig "$(cat "$file.sig")" --arg url "$base_url/download/$TAG/$(basename "$file")" \
    '.platforms[$k] = {signature: $sig, url: $url}' "$tmp/latest.json" > "$tmp/next.json"
  mv "$tmp/next.json" "$tmp/latest.json"
done
gh release upload "$TAG" "$tmp/latest.json" --clobber >&2

echo "$TAG"
