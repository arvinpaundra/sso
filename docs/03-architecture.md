# 03 — Architecture

## Stack

Go, `net/http`, GORM on PostgreSQL, `zitadel/oidc` (OpenID provider), Cobra, Viper, Zap, `golang-migrate`. One binary, one module at the repository root.

## Layout

The code layers and dependency rules are in [conventions.md](conventions.md); the domain words are in [glossary.md](glossary.md).

```
sso/
├── main.go  cmd/  internal/   # the service
├── migrations/                # SQL, with the first schema
├── scripts/                   # agent loop (TypeScript, run with Bun): verify, dispatch, next, merge-gate, recheck
├── .claude/                   # agent roles, skills, guard hook
├── .githooks/                 # post-checkout (worktree setup), pre-push (fast gate)
├── .github/                   # ci (verify + path guard), release, task issue and PR templates
└── docs/                      # specs; docs/agents/ for the loop
```

Bun is only needed to run the workflow scripts. The pages carry one small first-party script for busy states and resend countdowns (ADR 14); they work without it.

## Bounded contexts

| Context | Aggregates | Owns |
|---|---|---|
| `identity` | Account | Who someone is, and their linked provider logins |
| `session` | Session | Being signed in to the SSO |
| `client` | Client, Connection | Which apps exist, and who has used them |
| `grant` | AuthorizationCode, RefreshTokenFamily | What a Client was given |

Sign-in, error and signed-out pages are server-rendered with `html/template`. There is no frontend app.
