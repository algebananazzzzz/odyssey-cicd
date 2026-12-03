# Stack: Go Lambda

A Go handler shipped as a Lambda container image. `main.go` at the repo root
calls `lambda.Start(handler)`; the root `Dockerfile` builds a static
`linux/amd64` binary named `bootstrap` and runs it on
`public.ecr.aws/lambda/provided:al2023`.

The handler returns `events.APIGatewayV2HTTPResponse`. Behind an HTTP API
that is the response; on a scheduled invoke the return value is ignored, so
the same handler serves both architectures. Change the request type to match
the event source if you add one.

`make init` runs `go mod tidy` once to write `go.sum`. Commit it.

## Targets

- `setup` — `go mod download`.
- `check` — `gofmt -l` must print nothing, and `go vet ./...` must pass.
- `test` — `go test -race ./...` with coverage; unit tests only, no network,
  no credentials.
- `build` — `go build` to `bin/{{PROJECT}}`, a compile check; the deployed
  binary is built inside the Dockerfile.

Library code goes in `internal/` packages beside `main.go`.
