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
| 12 | SSO Session (FR-1): cookie `__Host-sid` (HttpOnly, Secure, `SameSite=Lax`, host-only, never `Domain=`) holding an opaque random ID; only its SHA-256 is stored. It ends 30 days after sign-in, or 7 days after the last Client sign-in; visiting `auth.<domain>` itself does not extend it (owner, 2026-12-11) | A signed, stateless cookie; idle time extended by any visit | Revocable server-side (FR-2); the FR counts idleness by Client sign-ins only |
| 13 | Protocol (FR-1): authorization code with PKCE S256 only; exact `redirect_uri` match; Authorization Codes single-use for 60 s; ES256 signing key from configuration with a `kid`; ID and JWT access tokens live 10 min; scopes `openid email profile`; **no refresh tokens yet** (owner, 2026-12-11) | Refresh tokens now; opaque access tokens stored in the database | FR-1 needs only the Person's identity at sign-in. JWT access tokens need no table |
| 14 | Pages work without JavaScript; one small first-party script, allowed by a CSP nonce, adds busy states and resend countdowns. The server enforces the same limits (owner, 2026-12-11) | No JavaScript, dropping the busy states; a frontend app | The screens need the busy states; the limits must hold without the script |
| 15 | Subject is `acc_` plus 26 random base32 characters. Identities are matched by provider and provider subject, never by email. A Google ID token is checked for `iss`, `aud`, `exp` and `email_verified`, not its signature: it comes straight from Google over TLS (OIDC Core §3.1.3.7) (owner, 2026-12-11) | Database ID as `sub`; verifying Google's signature | Stable and opaque; joining by email is refused by FR-1 |
| 16 | Passwords (supersedes the Google-only part of ADR 11): argon2id (`golang.org/x/crypto`). An email with no Account, or with no password, is checked against a dummy hash so timing reveals nothing. Each wrong password is a Sign-in Failure row for the email, existing or not; from the 5th within 15 minutes, password sign-in for that email is refused until 15 minutes after that 5th one. A password reset (FR-4) deletes the email's Sign-in Failures (owner, 2026-12-11) | bcrypt; locking the Account row | The FR counts per email, including emails with no Account, so nothing leaks |
| 17 | A Client is registered by the Operator in SQL with a name and an https `logo_url`; pages show the logo as an image (owner, 2026-12-11) | Logo bytes in the database; a registration screen | No registration screen yet (FR-1 Won't) |
| 18 | We check `client_id` and `redirect_uri` before `zitadel/oidc` handles `/authorize`, and answer an unknown one with our error page and a Reference code, never a redirect (owner, 2026-12-11) | Letting the library answer | The library answers with plain text or redirects; FR-1 wants our page |
| 19 | "Send a new link" on *Confirm your email first* is built with FR-3, which owns confirmation links and email; FR-1 shows the page and the button (owner, 2026-12-11) | Building the mailer and confirmation links in FR-1 | One home for confirmation links |
| 20 | Repository and end-to-end tests run PostgreSQL with `testcontainers-go` through Podman's Docker-compatible socket; they skip under `go test -short` (owner, 2026-12-11) | Docker Desktop; a shared test database | Podman is what the machines have |

## Open questions

Proposed, not approved. Each moves into the log above once decided.

| # | Question | Proposal |
|---|---|---|
| Q5 | How do Sign-out and account deletion reach Clients? | RP-initiated logout at `/logout` ends the SSO Session; back-channel logout notifies each connected Client server to server; deletion fans out the same way. Delivery guarantees are undecided |
| Q9 | Which endpoints are our own, beyond the OpenID Connect ones? | FR-1's pages and Google routes are listed in `07-api.md` when built; `DELETE /account` waits for its FR |
