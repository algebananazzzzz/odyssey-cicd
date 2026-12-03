
# go.mod ships without go.sum; resolve it once and commit both.
[ -f go.sum ] || go mod tidy
