# Deploy: GitHub Releases

No cloud and no Terraform: a deploy is a GitHub release. The deploy job runs
once per machine, Linux then macOS (one at a time), and on each
`make deploy ENV=<env>` runs `scripts/release-tauri.sh`:

1. Build this machine's installers for the deployed tag: `.deb` and `.rpm` on
   Linux, `.dmg` and the updater's `.app.tar.gz` for Apple Silicon on macOS.
   Updater artifacts are signed with `TAURI_SIGNING_PRIVATE_KEY`.
2. Create the tag's release if this is the first machine (a pre-release for
   preprod), and upload the installers and `.sig` files.
3. Add this platform to the release's `latest.json`, the manifest the in-app
   updater reads.

preprod releases `vX.Y.Z-beta` as a pre-release; prd releases `vX.Y.Z` as the
latest release, which is what installed apps update to. The app checks
`https://github.com/<repo>/releases/latest/download/latest.json`, so only prd
releases reach users' installed copies.

## Keys

`make init` generates a passwordless updater key pair at
`~/.tauri/{{PROJECT}}.key` (never in the repo) and sets the public half as the
`TAURI_UPDATER_PUBKEY` variable and the private half as the
`TAURI_SIGNING_PRIVATE_KEY` secret in each environment. Keep the private key:
losing it means installed copies can never verify another update. The release
stops early if either is unset.

macOS builds are not code-signed or notarized, so macOS warns the first time
someone opens the app.
