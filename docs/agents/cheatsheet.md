# Cheatsheet

Idioms workers had to discover, added by the decision thread after each feature (`/architect` step 7). Check here before using an API from memory, and read the module source (`go list -m -f '{{.Dir}}' <module>`) when unsure.

## zitadel/oidc v3 (provider, `pkg/op`)

- The provider is an `http.Handler`. We implement `op.Storage` (`pkg/op/storage.go`).
- It requires PKCE only for public clients (`AuthMethodNone`). For confidential clients we must reject a request without an S256 challenge ourselves.
- It advertises back-channel logout but does not send logout tokens. We send them.

## Tests

- HTTP: `httptest.NewRequest` + `httptest.NewRecorder`.
