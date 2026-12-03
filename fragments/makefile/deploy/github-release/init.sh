
# The updater signing key pair lives outside the repo. GitHub gets the public
# half as a variable and the private half as a secret, below.
key="$HOME/.tauri/{{PROJECT}}.key"
if [ ! -f "$key" ]; then
  mkdir -p "$HOME/.tauri"
  npx tauri signer generate --ci -w "$key" >&2
fi
export TAURI_UPDATER_PUBKEY="${TAURI_UPDATER_PUBKEY:-$(cat "$key.pub")}"
export TAURI_SIGNING_PRIVATE_KEY="${TAURI_SIGNING_PRIVATE_KEY:-$(cat "$key")}"
