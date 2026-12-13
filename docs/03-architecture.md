# 03 — Architecture

## Stack

- **be/**: Go, `net/http`, GORM on PostgreSQL, `zitadel/oidc` (OpenID provider), Cobra, Viper, Zap, `golang-migrate`. One module; `go.work` at the root runs it from there.
- **contract/**: our JSON API (`/api/*`) as an Effect `HttpApi` with Schemas; it generates `contract/openapi.json`, which Go's tests check (ADR 24).
- **fe/**: the sign-in app, Effect UI on Vite, served by Cloudflare Pages at `sso.<domain>` (ADRs 23, 25).

## Layout

The code layers and dependency rules are in [conventions.md](conventions.md); the domain words are in [glossary.md](glossary.md).

```
sso/
├── package.json  bun.lock     # Bun workspaces: contract, fe; scripts only
├── go.work                    # use ./be
├── be/                        # the Go service: go.mod, main.go, cmd/, internal/, migrations/
├── contract/                  # @sso/contract: /api as HttpApi + Schemas, openapi.json
├── fe/                        # @sso/fe: the pages; functions/ is the Pages Function (the origin proxy)
├── deploy/k8s/                # kube-oci manifests, applied by the release (12-deployment.md)
├── scripts/                   # agent loop (TypeScript, run with Bun): verify, dispatch, next, merge-gate, recheck
├── .claude/                   # agent roles, skills, guard hook
├── .githooks/                 # post-checkout (worktree setup), pre-push (fast gate)
├── .github/                   # ci (verify + path guard), release (12-deployment.md), task issue and PR templates
└── docs/                      # specs; docs/agents/ for the loop
```

## Serving

```
browser ─▶ sso.<domain> (Cloudflare Pages)
             ├─ static app (fe/dist)
             └─ allow-listed paths ─▶ Pages Function ─▶ Go origin (X-Origin-Secret, redirect: manual)
```

Only the paths in ADR 25 reach Go. The session cookie `__Host-sid` is set by Go and passed through, so the browser only ever sees `sso.<domain>`.

## Bounded contexts

| Context | Aggregates | Owns |
|---|---|---|
| `identity` | Account | Who someone is, and their linked provider logins |
| `session` | Session | Being signed in to the SSO |
| `client` | Client, Connection | Which apps exist, and who has used them |
| `grant` | AuthorizationCode, RefreshTokenFamily | What a Client was given |

Every page the Person sees is in `fe/`; Go serves only the OpenID Connect endpoints, `/api`, and the Google redirects.
