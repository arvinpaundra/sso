# sso

Single sign-on for the platform: one Google sign-in for every app, served at `sso.<domain>`.

Go, `net/http`, PostgreSQL. See [docs/03-architecture.md](docs/03-architecture.md), [docs/conventions.md](docs/conventions.md) and [docs/glossary.md](docs/glossary.md).

## Development

Needs Go, `golangci-lint` and Bun (the workflow scripts, `contract/` and `fe/`).

```
make setup     # enables .githooks (pre-push runs the fast gate)
make rest      # runs the server on :8000
make verify    # build, lint, tests (the CI gate)
```

## Agent workflow

`/feature FR-<id>` defines a requirement and its design; `/architect FR-<id>` splits it into task issues with locked tests and dispatches headless workers. See [docs/agents/loop.md](docs/agents/loop.md) and [AGENTS.md](AGENTS.md).
