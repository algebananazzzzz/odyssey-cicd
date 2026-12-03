# Stack: Node.js Lambda

A TypeScript handler bundled with esbuild into one file and shipped as a
Lambda container image. `src/index.ts` exports `handler`; the root
`Dockerfile` bundles it on `node:22` and runs it on
`public.ecr.aws/lambda/nodejs:22` with `CMD ["index.handler"]`.

The handler returns the API Gateway proxy shape (`statusCode`, `headers`,
`body`). Behind an HTTP API that is the response; on a scheduled invoke the
return value is ignored, so the same handler serves both architectures.

`make init` runs `npm install` once to create `package-lock.json`, which
`npm ci` in CI and in the Dockerfile require. Commit the lockfile.

## Targets

- `setup` — `npm ci`.
- `check` — prettier, eslint and `tsc --noEmit` must pass. Run
  `npx prettier --write .` before committing.
- `test` — vitest; unit tests only, no network, no credentials.
- `build` — esbuild bundle to `dist/index.js`. Runtime dependencies go in
  `dependencies` and are bundled in; there is no `node_modules` in the image.
