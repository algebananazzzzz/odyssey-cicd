
# npm ci in CI needs a lockfile.
[ -f package-lock.json ] || npm install
