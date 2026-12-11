# Cheatsheet

Idioms workers had to discover, added by the decision thread after each feature (`/architect` step 7). Check here before using an API from memory, and read the module source (`go list -m -f '{{.Dir}}' <module>`) when unsure.

## zitadel/oidc v3 (provider, `pkg/op`)

- The provider is an `http.Handler`. We implement `op.Storage` (`pkg/op/storage.go`).
- It requires PKCE only for public clients (`AuthMethodNone`). For confidential clients we must reject a request without an S256 challenge ourselves.
- It advertises back-channel logout but does not send logout tokens. We send them.

## Tests

- HTTP: `httptest.NewRequest` + `httptest.NewRecorder`.
- Tests live in the package's `test/` folder (package `test`) and see only exported names; export a small accessor (like `router.Patterns`) rather than test from inside the package.

## testcontainers-go on Podman

- Podman answers on `/var/run/docker.sock`, so testcontainers finds it with no `DOCKER_HOST`.
- Ryuk can't start under Podman (no `bridge` network). Developer machines set `ryuk.disabled=true` in `~/.testcontainers.properties`, so tests must terminate their own containers (`t.Cleanup`, or `TestMain` for a shared one).
- Use `modules/postgres` with `postgres.BasicWaitStrategies()` and the image `docker.io/library/postgres:17-alpine`: Podman needs the full image name.
