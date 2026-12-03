
# npm ci in CI and the Dockerfile needs a lockfile.
[ -f package-lock.json ] || npm install
