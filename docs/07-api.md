# 07 — HTTP API

The routes are the table in `be/internal/interfaces/rest/router`. Every row here is also a line in that package's route test. Our own JSON routes live under `/api` and are defined in `contract/` (ADR 24); only the allow-list in ADR 25 is reachable through `sso.<domain>`.

OpenID Connect endpoints follow the specification and sit at the root. Their rows are added with the feature that builds them.

## System

| Method | Path | Auth | Success | Notes |
|---|---|---|---|---|
| GET | `/healthz` | public | 204 | the readiness probe |

Every route but `/healthz` answers 403 without the origin proxy's `X-Origin-Secret` (ADR 25). Every answer carries `Cache-Control: no-store`, except `/keys` and discovery.

## Sign-in app (`/api`, ADR 24)

The bodies are the contract's (`contract/openapi.json`): a success Schema, or a tagged error `{_tag, message, …}`. A body the contract's Schemas refuse gets an empty 400.

| Method | Path | Auth | Success | Notes |
|---|---|---|---|---|
| POST | `/api/sign-in` | public; JSON with the issuer's `Origin` (ADR 27) | 200 `{redirect}`, sets `__Host-sid` | 401 InvalidCredentials, 429 TooManyAttempts, 403 EmailNotConfirmed, 410 AuthRequestExpired, 500 Unexpected |
| GET | `/api/me` | `__Host-sid` | 200 Account | 401 NotSignedIn; never extends the SSO Session |
| PATCH | `/api/me` | `__Host-sid`; JSON with the issuer's `Origin` (ADR 27) | 200 Account | `{name}` (ADR 48), trimmed; 401 NotSignedIn, 500 Unexpected |
| POST | `/api/sign-out` | `__Host-sid`; JSON with the issuer's `Origin` (ADR 27) | 200 `{redirect}`, clears `__Host-sid` | `{signOutRequestId?}` (ADR 38); without a live SSO Session also 200 to `/signed-out`; 410 SignOutRequestExpired |
| GET | `/api/google-outcome` | public | 200 GoogleOutcome | `?auth_request_id`, or without it the `__Host-google-outcome` cookie (ADR 32); 404 NotFound |
| POST | `/api/sign-up` | public; JSON with the issuer's `Origin` | 200 `{email}` | 409 AccountExists `{email, state}` when the email already has an Account (ADR 46); 500 Unexpected |
| POST | `/api/confirm-email` | public; JSON with the issuer's `Origin` | 200 `{redirect}`, sets `__Host-sid` | the Confirmation Link's token (ADRs 35, 36); 410 LinkExpired `{email}` or `{email: null}`, 500 Unexpected |
| POST | `/api/confirmation-links` | public; JSON with the issuer's `Origin` | 200 `{email}` | always; sends a new link at most once a minute per email (ADR 37); 500 Unexpected |
| POST | `/api/reset-links` | public; JSON with the issuer's `Origin` | 200 `{email}` | always, before the email is looked up (ADR 41); the email goes out in the background, at most once a minute per Account (ADR 45); 500 Unexpected |
| POST | `/api/reset-links/check` | public; JSON with the issuer's `Origin` | 200 `{email}` | the Reset Link's token, which stays unused (ADR 43); 410 ResetLinkExpired, 500 Unexpected |
| POST | `/api/reset-password` | public; JSON with the issuer's `Origin` | 200 `{redirect}`, sets `__Host-sid` | `{token, password}`; ends every other SSO Session of the Account (ADR 42); 410 ResetLinkExpired, 500 Unexpected |

## Clients' servers (`/api`, ADR 56)

Called by a Client's own server, with the Client's credentials and no `Origin`. The bodies are the contract's, as above.

| Method | Path | Auth | Success | Notes |
|---|---|---|---|---|
| POST | `/api/accounts/lookup` | `client_secret_basic` | 200 `{accounts}` | `{subjects}`, 1 to 200; only Accounts linked to that Client, the others are left out without a reason; 401 InvalidClient, 500 Unexpected |

## Google (ADRs 15, 29, 31, 32)

| Method | Path | Auth | Success | Notes |
|---|---|---|---|---|
| GET | `/login/google` | public | 302 to Google, sets `__Host-google-state` | `?auth_request_id` when a Client sent the Person |
| GET | `/callback/google` | `__Host-google-state` | 302 to `/authorize/callback?id=…`, or `/` with no Auth Request; sets `__Host-sid` | an outcome: 302 to `/google?auth_request_id&client_id`; anything else: 302 to `/error?reference` |

## OpenID Connect (ADRs 4, 13, 18, 30, 38)

| Method | Path | Auth | Success | Notes |
|---|---|---|---|---|
| GET | `/authorize` | public | 302 to `/login?auth_request_id&client_id`, or with a live `__Host-sid` straight to `/authorize/callback` | unknown Client or `redirect_uri`: 302 to `/invalid-link?reference`; `prompt=none` with no SSO Session: `error=login_required` to the Client |
| GET | `/authorize/callback` | public | 302 to the Client with `code` and `state` | the Auth Request must be signed in |
| POST | `/oauth/token` | `client_secret_basic` | 200 tokens | code + PKCE S256 |
| GET, POST | `/userinfo` | access token | 200 claims | |
| GET, POST | `/logout` | public | 302 to the registered `post_logout_redirect_uri`, or `/signed-out?client_id`; clears `__Host-sid` | RP-Initiated Logout (ADR 38): a request that doesn't name the Person goes to `/sign-out?sign_out_request_id&client_id`. Back-channel logout tokens follow (ADRs 39, 40) |
| GET | `/keys` | public | 200 JWKS | cacheable |
| GET | `/.well-known/openid-configuration` | public | 200 discovery | cacheable |

The `jti` of the ID token and of the access token is the Auth Request's ID; once it is revoked (ADR 53) `/userinfo` answers 403.

## Account, for Clients (ADRs 51–55)

Called by a Client's server, with its secret and the Person's ID token. Errors are `{error, error_description}`: 400 `invalid_request`, 401 `invalid_client`, 401 `login_required` (have the Person sign in again), 500 `server_error`.

| Method | Path | Auth | Success | Notes |
|---|---|---|---|---|
| POST | `/account/unlink` | `client_secret_basic`; form field `id_token` | 204 | unlinks the Client itself; it gets no notice |
| DELETE | `/account` | `client_secret_basic`; header `ID-Token` | 204 | only for a Client with `can_delete_accounts`, else 403 `unauthorized_client`; every linked Client gets a Deletion Notice |
