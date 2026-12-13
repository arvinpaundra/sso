# 12 — Deployment

## Topology

```
Browser ──▶ https://sso.arvinpaundra.xyz  (Cloudflare, one origin)
              ├─ /*            ─▶ Cloudflare Pages: fe static app
              └─ allow-list    ─▶ Pages Function fe/functions/[[path]].ts  (X-Origin-Secret, X-Real-IP, redirect: manual)
                                    └─ fetch ─▶ https://sso-origin.arvinpaundra.xyz  (Cloudflare-proxied, Full (strict))
                                                  ─▶ kube-oci Traefik websecure, TLS passthrough (IngressRouteTCP)
                                                       ─▶ ns sso: sso-api (Go, TLS with the Origin CA certificate)
                                                                │
                                                                ▼
                                                  ns database: postgres-postgresql
```

The allow-list and the origin secret are ADR 25; the TLS hop to Go is ADR 33; this layout is ADR 47.

## Frontend: Cloudflare Pages

- Project `sso`, production branch `master`, custom domain `sso.arvinpaundra.xyz`.
- Build: `bun install --frozen-lockfile && bun run --cwd fe build` produces `fe/dist`. No build-time variables: the app calls relative paths.
- `fe/public/_routes.json` sends only the allow-list to the Function; `_redirects` is the app's fallback; `_headers` holds the CSP.
- `fe/wrangler.toml` holds the project name and `API_ORIGIN = https://${API_HOST}`, filled in by the release. `ORIGIN_SECRET` is a Pages secret, set by every release from the same GitHub secret as Go's `SSO_ORIGIN_SECRET`.

## Backend: kube-oci

### Image

`be/Containerfile`, built from `be/` as the context: a static Go binary (`CGO_ENABLED=0`, `GOWORK=off`) on `gcr.io/distroless/static-debian12:nonroot` (UID 65532, CA certificates included). The node `mio-vnc` is **arm64**; the release builds on GitHub's `ubuntu-24.04-arm` runner. Locally: `podman build --platform linux/arm64 -f be/Containerfile be`.

### Manifests (`deploy/k8s/`, plain YAML)

| File | Content |
|---|---|
| `namespace.yaml` | `sso` |
| `deployment.yaml` | `sso-api`: 1 replica, rolling (below); `rest -p 8443`; env from the `sso-api` Secret; readiness and liveness `HTTPS GET /healthz` (answered without the origin secret); `requests: 50m/64Mi`, `limits: 256Mi` memory, no CPU limit (bcrypt); non-root, read-only root, no capabilities; a 10 s `preStop` sleep. `IMAGE` and `RELEASE` are filled in by the release |
| `service.yaml` | ClusterIP 443 → 8443 |
| `ingressroute.yaml` | Traefik `IngressRouteTCP` on `websecure`, `HostSNI(${API_HOST})`, `tls.passthrough`. The origin is reached only by the Pages Function |
| `ingress-dns.yaml` | An `Ingress` that only gives external-dns the proxied `${API_HOST}` record (target `${API_TARGET_IP}`). Its class, `external-dns`, is one Traefik doesn't serve, so it adds no route |

The `sso-api` Secret is not a file: the release builds it with `kubectl create secret generic --dry-run=client | kubectl apply`, because the signing key and the TLS pair are multi-line PEM.

**No Traefik rate limit:** a TCP passthrough route can't see HTTP. Abuse limits are the server's own (ADRs 16, 37, 45).

**DNS:** external-dns watches only `Ingress`, not `IngressRouteTCP`, so `ingress-dns.yaml` exists for it alone; external-dns reads Ingresses of every class. It must not be of class `traefik`: Traefik would add an HTTP route for the host on `websecure` that takes the connections from the passthrough route, and Cloudflare would answer 526. Deleting it deletes the record (`--policy=sync`).

**Migrations** never run at boot. Every release runs them before the rollout, as a one-off pod `sso-migrate` on the release's own image (`sso migrate up`, env from the `sso-api` Secret). `golang-migrate` applies only what is pending and takes a lock. A failed migration fails the release before the rollout, and the running version keeps serving.

**Rollout:** `RollingUpdate` with `maxSurge: 1`, `maxUnavailable: 0`. The old pod serves until the new one is ready, so for that moment the old version runs against the new schema: **every migration must work with the previous release** (add first, remove in a later release). Two pods at once are safe for the back-channel logout loop, which claims rows with `SKIP LOCKED`.

### Database (existing `database/postgres-postgresql`)

The `sso` database and role are created once (checklist); the server reaches it at `postgres-postgresql.database.svc.cluster.local:5432/sso`.

## Versions

`vMAJOR.MINOR.PATCH`, `v0` until the service is proven in production:

- **Minor** counts the features shipped: FR-1 to FR-4 make the first release `v0.4.0`, and FR-5 ships as `v0.5.0`.
- **Patch** is fixes only: `v0.4.1`.
- **`v1.0.0`** once the deployed service passes the OpenID conformance suite (Basic OP), the acceptance bar of ADR 4.

## Release

The owner pushes a tag on a master commit whose CI has finished. Nothing else deploys. `.github/workflows/release.yml`, one run at a time:

1. **image:** built on an arm64 runner, pushed to `ghcr.io/arvinpaundra/sso-api:<tag>`.
2. **secret:** the `sso-api` Secret is rebuilt from the GitHub secrets and variables on every run (values masked in logs).
3. **migrate:** the pending migrations, from the release's image. A failure stops the release here.
4. **rollout:** the manifests are applied with the tag's image; `kubectl rollout status --timeout=180s`. A pod that never becomes ready is undone with `kubectl rollout undo` (it never served), and the run fails. A release that became healthy is never rolled back automatically.
5. **web:** only after the origin is healthy: `vite build`, `wrangler pages secret put ORIGIN_SECRET`, `wrangler pages deploy` from `fe/`, tagged with the commit hash.

**Roll back:** re-run the older tag's release run (GitHub allows it for 30 days), or *Actions → release → Run workflow* with that tag. Migrations are not reversed, which is why they stay backward compatible.

**Rotating the origin secret:** change `SSO_ORIGIN_SECRET` and release. Between the rollout and the Pages deploy (about a minute) the proxy still sends the old value and Go answers 403.

### GitHub repository secrets

Repository-scoped (*Settings → Secrets and variables → Actions → Repository secrets*); no job uses an environment.

| Secret | Value |
|---|---|
| `KUBECONFIG` | base64 of a kubeconfig holding only the `kube-oci` context, set as its current context |
| `SSO_DATABASE_URL` | `postgres://sso:<password>@postgres-postgresql.database.svc.cluster.local:5432/sso`; the only place the `sso` role's password lives |
| `SSO_SIGNING_KEY` | PKCS#8 PEM ECDSA P-256 private key (multi-line), generated for production only |
| `SSO_GOOGLE_CLIENT_ID`, `SSO_GOOGLE_CLIENT_SECRET` | the Google OAuth client |
| `SSO_ORIGIN_SECRET` | at least 32 random bytes; also the Pages secret `ORIGIN_SECRET` |
| `SSO_TLS_CERT`, `SSO_TLS_KEY` | the Cloudflare Origin CA certificate and its key for `sso-origin.arvinpaundra.xyz` (PEM) |
| `SSO_RESEND_API_KEY` | a Resend API key with sending access |
| `CLOUDFLARE_API_TOKEN` | a token with *Cloudflare Pages: Edit* |
| `CLOUDFLARE_ACCOUNT_ID` | the account that holds the Pages project |

### GitHub repository variables

| Variable | Value |
|---|---|
| `SSO_ISSUER` | `https://sso.arvinpaundra.xyz` |
| `API_HOST` | `sso-origin.arvinpaundra.xyz` |
| `API_TARGET_IP` | `140.245.111.204`, the node's public address, as in Voca |
| `SSO_MAIL_FROM` | a bare address on a domain verified at Resend, e.g. `no-reply@arvinpaundra.xyz` |

## First-release checklist

One-time steps only the owner does, in order. Run `kubectl config use-context kube-oci` first.

1. **Database**, in `kubectl -n database exec -it postgres-postgresql-0 -- psql -U postgres`; check `SHOW max_connections;` leaves room:
   ```sql
   CREATE ROLE sso LOGIN PASSWORD '<the password in SSO_DATABASE_URL>';
   CREATE DATABASE sso OWNER sso;
   REVOKE ALL ON DATABASE sso FROM PUBLIC;
   ```
2. **Origin certificate:** Cloudflare → `arvinpaundra.xyz` → SSL/TLS → Origin Server → Create certificate for `sso-origin.arvinpaundra.xyz` (RSA or ECC, 15 years). Keep the certificate and key for step 7.
3. **SSL mode:** Cloudflare → `arvinpaundra.xyz` → Rules → Configuration Rules → hostname equals `sso-origin.arvinpaundra.xyz` → SSL: **Full (strict)**. The rule leaves Voca's and Grafana's mode as it is. The DNS record itself comes from external-dns on the first release.
4. **Signing key and origin secret:**
   ```bash
   openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -pkeyopt ec_param_enc:named_curve -out creds/signing-key.pem
   openssl rand -hex 32   # SSO_ORIGIN_SECRET
   ```
   `ec_param_enc:named_curve` matters with macOS's LibreSSL: its default writes the curve's parameters out in full, and Go refuses that key ("unknown elliptic curve").
5. **Google OAuth:** Google Cloud Console → Credentials → the OAuth client → authorized redirect URI `https://sso.arvinpaundra.xyz/callback/google`.
6. **Resend:** the domain of `SSO_MAIL_FROM` verified, and an API key.
7. **GitHub secrets and variables**, every one in the tables above. Multi-line values from files:
   ```bash
   gh secret set SSO_SIGNING_KEY < creds/signing-key.pem
   gh secret set SSO_TLS_CERT < creds/origin.pem
   gh secret set SSO_TLS_KEY < creds/origin-key.pem
   kubectl config view --minify --flatten --context kube-oci | base64 | gh secret set KUBECONFIG
   ```
   Keep the files in `creds/` (git-ignored) or delete them.
8. **Cloudflare Pages:** `bunx wrangler@4.20.0 pages project create sso --production-branch master`, then Pages → sso → Custom domains → add `sso.arvinpaundra.xyz`.
9. **First release:** `git tag v0.4.0 origin/master && git push origin v0.4.0`. It migrates the fresh database itself. GHCR makes a new package private: if the migrate step times out on `ImagePullBackOff`, set *Packages → sso-api → Package settings → visibility* to Public and re-run the release.
10. **Clients**, after the first release created the tables: one row per app in `psql -d sso` (ADR 17), with `secret_hash` the hex SHA-256 of a random secret of at least 32 bytes, kept by the app:
    ```sql
    INSERT INTO clients (client_id, name, logo_url, secret_hash, redirect_uris, post_logout_redirect_uris, backchannel_logout_uri, initiate_login_uri)
    VALUES ('<client_id>', '<Name>', 'https://…/icon.svg', '<hex sha256>', '{https://…/callback}', '{https://…/}', NULL, NULL);
    ```
    A Client that should hear of deleted Accounts also gets `account_deletion_uri`; one that may delete them, `can_delete_accounts = true` (ADRs 54, 55).
    Keep `fe/src/brands.ts` in step (ADR 28).
11. **Check:** `curl -s https://sso.arvinpaundra.xyz/.well-known/openid-configuration` names the issuer, and `curl -sk https://sso-origin.arvinpaundra.xyz/keys` answers 403 (no origin secret).
