# Code conventions

## Layout

Go lives in `be/`; every Go path below is relative to it. `contract/` and `fe/` are in "Contract and app" below.

```
main.go
cmd/                         cobra commands: root, rest, migrate
internal/
  domain/<context>/          aggregates, value objects, domain events, errors, repository interfaces
  application/<context>/     use cases, one per file
  interfaces/rest/           router, handler, middleware, request and response types
  infrastructure/<context>/  GORM models and repositories, unit of work, adapters to outside services
  core/                      shared, domain-free helpers
  config/  database/
migrations/                  YYYYMMDDHHMMSS_name.up.sql and .down.sql
```

Bounded contexts: `identity`, `session`, `client`, `grant`. A folder is created when its first file is.

## Dependencies

`interfaces` → `application` → `domain` ← `infrastructure`. `cmd` wires them. `golangci-lint` (depguard) enforces:

- `domain` imports no `net/http`, GORM, OIDC library or outer layer.
- `application` imports no `net/http`, GORM, `interfaces` or `infrastructure`.
- A context's domain package never imports another context's domain package. Refer to another aggregate by its ID.

## Domain

- Words come from [glossary.md](glossary.md).
- State changes go through aggregate methods, which keep the invariants. No setters that skip them.
- A value with rules (Subject, redirect URI, token hash) is a value object with a constructor that validates it.
- One repository per aggregate, split into a reader and a writer interface: `AccountReader`, `AccountWriter`.
- No GORM or JSON tags.
- Errors are sentinels in the context's domain package: `ErrAccountNotFound`. A repository returns the sentinel, never `nil, nil`.

## Application

- One use case per file: a struct, `New<UseCase>(dependencies)` and `Execute(ctx, input)`.
- Dependencies are domain interfaces, passed to the constructor.
- A use case may coordinate several contexts. An aggregate may not.
- A use case that depends on the time takes a `clock.Clock` (`domain/clock`), never `time.Now()`, and reads it once per call. Production passes `infrastructure/clock.System`; tests pass a fake they move forward.
- A change that touches more than one row or aggregate runs in a unit of work: `Begin`, `defer Rollback`, `Commit`. The transaction's repositories come from the unit of work.

## Interfaces (HTTP)

- `net/http` only, with `http.ServeMux` method patterns. Middleware is `func(http.Handler) http.Handler`.
- A handler decodes, validates, calls one use case, and maps errors with `errors.Is`.
- `/api` answers with the bodies the contract defines (`contract/openapi.json`): the success Schema, or a tagged error `{"_tag", "message", …}`; a body the contract's Schemas refuse gets an empty 400. OpenID Connect endpoints answer exactly as the specification says.
- Never return an internal error's text to the caller; log it and answer with a generic message.
- Every route is a row in the router's route table, in its test and in [07-api.md](07-api.md).

## Persistence (GORM)

- Models live in `infrastructure` and are mapped to and from aggregates there.
- Always `db.WithContext(ctx)`.
- Updates name their columns (`Select(...)` or a map): `Updates(struct)` skips zero values.
- A read that leads to a write (code exchange, token rotation) happens inside the unit of work with `clause.Locking{Strength: "UPDATE"}`.
- Schema changes are SQL migrations (`golang-migrate`). No `AutoMigrate`.
- Nothing is hard-deleted and no foreign key cascades (ADR 21). Reads of `accounts`, `identities` and `clients` filter `deleted_at IS NULL`; unique indexes are partial on live rows.

## Security

- Store only hashes of session IDs, Authorization Codes, refresh tokens and Client secrets.
- Random values come from `crypto/rand`.
- Never log tokens, codes, secrets or cookies.
- The request context key is a private type, never a string.

## Configuration and logging

- `viper` reads the environment, in `internal/config` only (added with the first setting). Others receive values through constructors. No package-level globals.
- `zap`, passed as a dependency.

## Tests

- Standard `testing`, table-driven. Every package keeps its tests, unit and integration alike, in its own `test/` folder: `be/internal/config/test/config_test.go` tests `be/internal/config`. The folder's package is `test`, and its tests use only exported names.
- A package whose tests use `databasetest` has a `main_test.go` with `func TestMain(m *testing.M) { os.Exit(databasetest.Main(m)) }`, so its databases are dropped. Every test binary, in every worktree, shares the one container `sso-test-postgres-17`, which stays running.
- Domain and application tests use small hand-written fakes.
- Repository tests run against PostgreSQL with `testcontainers-go`, and skip under `go test -short`.
- HTTP behaviour is tested end to end with `internal/app/apptest`: the whole server over TLS, PostgreSQL, a fake Google, and a browser-like client. `GetAPI` and `PostAPI` check every `/api` answer against the contract.
- A stub returns `errors.New("not implemented: <TASK>")`. It never panics: a panic hides every other test in the package.

## Comments

Normal Go practice: doc comments where a name is not enough, and comments that say why. Never comments that repeat the code. Never cite an ADR, an FR, a task or a path in `docs/`, in Go, TypeScript or SQL: write the reason itself, since docs cite code and not the other way round. The ast-grep rules in `lint/references.yml` refuse it in Go and TypeScript.

## Contract and app (TypeScript)

- Bun workspaces, `tsc` strict, Voca's ast-grep rules (`bun run lint`). Effect UI packages are pinned to one commit SHA (ADR 23).
- `contract/`: one `HttpApi` for `/api`, a Schema for every request, response and error. `bun run --cwd contract openapi` rewrites `contract/openapi.json`; commit it with the change.
- `fe/`: one Component per FR screen; the copy comes word for word from the FR's **Screens**, the look from `docs/design/base.html`. The brand comes from `client_id` in the query and the fixed list in `fe/src/brands.ts` (ADR 28).
- `fe/` calls Go only through the client generated from `contract/`, with JSON bodies (ADR 27). It never stores a token: the session is the HttpOnly cookie.
- `fe/functions/`: the origin proxy of ADR 25; it forwards the allow-list only, with `redirect: "manual"`.
- Tests: a few cases per screen, in `fe/src/<feature>/test/`, against a fake API built from `contract/`.

