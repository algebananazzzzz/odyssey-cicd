#!/usr/bin/env bash
# Installs what a Tauri build needs on Debian/Ubuntu before cargo gets far
# enough to fail on a missing pkg-config library.
set -euo pipefail

command -v dpkg-query >/dev/null 2>&1 || {
  echo "only Debian/Ubuntu (apt) is automated; install the Tauri prerequisites for your distro:" >&2
  echo "  https://v2.tauri.app/start/prerequisites/#linux" >&2
  exit 1
}

pkgs=(
  build-essential pkg-config file libssl-dev libxdo-dev
  libgtk-3-dev libwebkit2gtk-4.1-dev libayatana-appindicator3-dev librsvg2-dev
)
missing=()
for p in "${pkgs[@]}"; do
  dpkg-query -W -f='${Status}' "$p" 2>/dev/null | grep -q "install ok installed" || missing+=("$p")
done
if ((${#missing[@]})); then
  sudo=""
  [ "$(id -u)" -eq 0 ] || sudo=sudo
  echo "installing system packages: ${missing[*]}" >&2
  $sudo apt-get update
  $sudo apt-get install -y "${missing[@]}"
fi
