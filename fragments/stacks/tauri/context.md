# Stack: Tauri desktop app

A Tauri 2 app: `src/index.html` is the whole frontend (no bundler, no
framework; add one later and point `build.frontendDist` at its output), and
`src-tauri/` is the Rust side. `src-tauri/src/lib.rs` registers the updater
plugin and, on start, checks for a newer release, installs it and restarts.

The committed `tauri.conf.json` keeps `version` at `0.0.0` and the updater's
`endpoints` and `pubkey` empty. Releases fill all three at build time from the
git tag, the GitHub repository and the `TAURI_UPDATER_PUBKEY` variable, so
nothing is committed back. Dev builds have no endpoint, and the update check
only logs that it failed.

`make init` runs `npm install` once to create `package-lock.json`. Commit it.

## Targets

- `setup` — `npm ci`, plus `scripts/linux-deps.sh` on Linux (apt packages
  WebKitGTK needs).
- `check` — `cargo fmt --check` and `cargo clippy -D warnings`.
- `test` — `cargo test`.
- `build` — `tauri build --no-bundle`: compiles the release binary without
  packaging installers. Packaging happens in `make deploy`.
