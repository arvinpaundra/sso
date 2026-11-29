# 13 — Decisions & Open Questions

## ADR log

| # | Decision | Alternatives | Why |
|---|---|---|---|
| 1 | Headless agent loop and CI gate; its scripts are TypeScript and check Go | Hand-written PRs; porting the scripts to Go | Cheap headless workers, path guard and locked tests pin behaviour; one gate (`bun scripts/verify.ts`) locally, in the pre-push hook and in CI |
| 2 | No shared contract package: the HTTP contract is OpenID Connect plus `07-api.md`, pinned by a route test (owner, 2026-11-29) | Effect `HttpApi` in `contract/`; OpenAPI with code generation | Clients speak standard OIDC; there are few endpoints of our own |
| 3 | Cookie sessions: `__Host-sid` on `auth.<domain>`; each app backend is a confidential client with its own HttpOnly cookie; no tokens in `localStorage` (owner, 2026-11-29) | No cookies, with the identity provider's session as the SSO session | A full-page redirect carries only cookies, so silent sign-in needs one; scripts cannot read an HttpOnly cookie |
| 4 | `zitadel/oidc` v3 as the OpenID provider; we implement its storage and enforce code + PKCE (S256) only; the OpenID conformance suite (Basic OP) is the acceptance bar (owner, 2026-11-29) | Hand-rolled subset with `go-jose` | A maintained library is safer for protocol code. Its README certifies the relying-party side only, so conformance is ours to prove. It does not send back-channel logout tokens or require PKCE of confidential clients; both are our work |
| 5 | Connected apps are two tables: `clients` (app registry) and `connections` (which account used which app, first and last use, revoked) (owner, 2026-11-29) | User-facing app list with per-app revoke; third-party apps with consent | Only first-party apps exist |
| 6 | The service is written in Go (owner, 2026-11-29) | TypeScript on Bun with Effect | The owner's choice |
| 7 | `net/http`, GORM, PostgreSQL, Cobra, Viper, Zap, `golang-migrate`; one module at the repository root, layered under `internal/` (owner, 2026-11-29) | Gin; `pgx` with hand-written SQL | The standard router is enough and the OIDC library mounts on it; GORM supports the row locks rotation needs |
| 8 | Domain-driven design with four bounded contexts and a shared glossary; use cases live in `application/`, outside `domain/` (owner, 2026-11-29) | Use cases inside `domain/` | One language in code and docs; the domain stays free of transport and storage |
| 9 | No coverage gate; Go comments are allowed (owner, 2026-11-29) | Porting diff coverage to Go; keeping the comment ban | Locked tests pin behaviour; doc comments are normal Go |
| 10 | The SSO is its own service and repository, served at `auth.<domain>`; apps sit on subdomains of the same domain | Sign-in built into each app; apps on separate domains | One account everywhere. Same-site subdomains make `SameSite=Lax` cookies and top-level redirects work, without iframes |
| 11 | Google is the only sign-in provider for now; `accounts.password_hash` is nullable and provider logins live in an `identities` table | A Google ID column on the account | More providers, or passwords, can be added without reshaping accounts |

## Open questions

Proposed, not approved. Each moves into the log above once decided.

| # | Question | Proposal |
|---|---|---|
| Q1 | How long does an SSO Session live, and what does its cookie look like? | `__Host-sid`, HttpOnly, Secure, `SameSite=Lax`, host-only, never `Domain=`; an opaque ID stored server-side and revocable; idle limit about 7 days, absolute about 30 days |
| Q2 | Which protections are required? | `state`, `nonce`, exact redirect URI match, single-use Authorization Codes expiring in 60 s, CSRF protection on cookie-backed POSTs, rate limits on sign-in and token endpoints, an audit log, no consent screen for first-party Clients, argon2id once passwords exist. No implicit or password grants |
| Q3 | How are tokens signed and how long do they live? | ES256 with `kid`; the key set publishes the current and previous key; keys are kept in a secret store, not the database; one `aud` per Client; ID and access tokens 5 to 15 minutes; refresh tokens rotate with reuse detection, per Client and per SSO Session |
| Q4 | What identifies an Account to Clients? | An opaque, stable Subject (`acc_…`), never the database ID. Identities are matched by provider and provider subject, never by email |
| Q5 | How do Sign-out and account deletion reach Clients? | RP-initiated logout at `/logout` ends the SSO Session; back-channel logout notifies each connected Client server to server; deletion fans out the same way. Delivery guarantees are undecided |
| Q6 | Is Google's ID token signature checked? | Check `iss`, `aud`, `exp` and `email_verified`; the signature may be skipped (OIDC Core §3.1.3.7) when the token comes straight from Google over TLS |
| Q7 | Which scopes come first? | `openid email profile`. Calls between apps (client credentials) are out of scope for now |
| Q8 | What is the first data model? | `accounts`, `identities` (unique provider and provider subject), `clients` (secret hash, redirect URIs, post-logout URIs, back-channel logout URI), `connections` (one per Account and Client), `sessions`, `authorization_codes`, `refresh_tokens`; only hashes of secrets, codes and tokens are stored |
| Q9 | Which endpoints are our own, beyond the OpenID Connect ones? | `/login/google`, `/callback/google`, `DELETE /account`; pages are minimal server-rendered HTML |
