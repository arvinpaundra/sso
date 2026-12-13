# Cheatsheet

Idioms workers had to discover, added by the decision thread after each feature (`/architect` step 7). Check here before using an API from memory, and read the module source (`go list -m -f '{{.Dir}}' <module>`) when unsure.

## zitadel/oidc v3 (provider, `pkg/op`)

- The provider is an `http.Handler`. We implement `op.Storage` (`pkg/op/storage.go`).
- It requires PKCE only for public clients (`AuthMethodNone`). For confidential clients we must reject a request without an S256 challenge ourselves.
- It advertises back-channel logout but does not send logout tokens. We send them.
- `op.VerifyIDTokenHint` returns an expired hint's claims together with an `op.IDTokenHintExpiredError` **value**. Match it with `var expired op.IDTokenHintExpiredError`; `errors.As` with a pointer (`*op.IDTokenHintExpiredError`) compiles but never matches.
- Outside the library's own requests the issuer isn't in the context: set it with `op.ContextWithIssuer(ctx, issuer)` before calling a verifier.
- The ID that `CreateAccessToken` returns is the access token's `jti`, and `SetUserinfoFromToken` gets it back as `tokenID`. `AppendClaims("jti", …)` in `SetUserinfoFromRequest` gives the ID token one, which `op.VerifyIDTokenHint` returns as `claims.JWTID`.
- `/userinfo` answers 403 when `SetUserinfoFromToken` returns an error, and 401 only for a token that is missing or doesn't verify.

## Tests

- End-to-end HTTP tests use `internal/app/apptest`: `apptest.New(t)` starts the whole server, and its `Browser` keeps cookies, sends the proxy's secret and never follows redirects. Seed with its helpers (`SeedPasswordAccount`, `SeedSession`, …), not through another task's endpoints.
- `apptest` shares one database per test binary and empties it in each `New`. Don't create a database per subtest: dozens of them crash Postgres when packages run in parallel.

- HTTP: `httptest.NewRequest` + `httptest.NewRecorder`.
- Tests live in the package's `test/` folder (package `test`) and see only exported names; export a small accessor (like `router.Patterns`) rather than test from inside the package.

## App tests

- A fake given to `Service.of({...})` must have every method. Adding one to `SsoClient` or `Navigation` breaks the typecheck of locked tests on other open branches, so add it to their fakes too.
- `bun run --cwd fe test -- <path>` takes a path relative to `fe/`: `src/profile/test/profile.play.test.ts`, without `fe/`.
- A fake of `SsoClient` hides how HTTP errors are mapped. Test that in `fe/src/api/test`, where the real client gets a faked answer.

## GORM

- `db.Raw(...).Scan(&b)` can't read a Postgres `bytea` into a `[]byte`; use `db.Raw(...).Row().Scan(&b)`.
- A `[]byte` argument to `db.Raw` or `db.Exec` is expanded like a slice into several values. Pass bytes as hex: `decode(?, 'hex')` with `hex.EncodeToString(b)`.
- In a raw `INSERT … SELECT`, a NULL for a `uuid` column needs its type: `CAST(NULL AS UUID)`.
- A write that spans contexts stays in one transaction: each context's `infrastructure` package exports a function that takes the caller's `*gorm.DB` transaction, like `RevokeAccountSessions`.

## golang.org/x/crypto/bcrypt

- `GenerateFromPassword` refuses a password over 72 bytes, but `CompareHashAndPassword` silently compares only the first 72. Check the length yourself before both.

## Headless sessions

- `gh api` needs approval, so inline review comments can't be read; `gh pr view --comments` shows only the PR's general comments. The finding quotes the inline ones.
- `gh pr create --body "…"` with a multi-line body is denied: write the body to a file outside the repo with your Write tool and pass `--body-file`.
- Heredocs (`cat > f <<EOF`), `for` loops, `$(…)` and commands joined with `;` are denied too: use your file tools, and run one command at a time.
- `gh pr edit`, `git mv` and `git rm` are not allowed: open the PR with its final body, and move or delete files with your file tools.
- `git checkout <branch> -- <file>` and `go doc` are not allowed, nor is searching the module cache. A corrected locked test therefore reaches a worker through a new dispatch branch, and the context pack pastes the library signatures the task needs.
- Desktop Chrome won't open a window narrower than about 500px, so a 390px headless screenshot is a 500px layout, cropped. Check phone widths with a device emulator or the CSS breakpoints, not a narrow window.

## testcontainers-go on Podman

- Podman answers on `/var/run/docker.sock`, so testcontainers finds it with no `DOCKER_HOST`.
- Ryuk can't start under Podman (no `bridge` network). Developer machines set `ryuk.disabled=true` in `~/.testcontainers.properties`, so tests must terminate their own containers (`t.Cleanup`, or `TestMain` for a shared one).
- Use `modules/postgres` with `postgres.BasicWaitStrategies()` and the image `docker.io/library/postgres:17-alpine`: Podman needs the full image name.
