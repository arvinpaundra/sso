/**
 * The proxy to the Go origin. `_routes.json` sends only the allow-list here; this checks it again.
 * Runs only on Cloudflare Pages.
 */
export interface Env {
  readonly API_ORIGIN: string
  readonly ORIGIN_SECRET: string
}

/** Paths forwarded to Go: an exact path, or a prefix when it ends with `/`. */
export const allowList: ReadonlyArray<string> = [
  "/api/",
  "/authorize",
  "/authorize/callback",
  "/oauth/token",
  "/userinfo",
  "/keys",
  "/.well-known/openid-configuration",
  "/login/google",
  "/callback/google"
]

/**
 * Forwards an allowed request to `API_ORIGIN` with `redirect: "manual"`, `X-Origin-Secret`,
 * and `X-Real-IP` from `CF-Connecting-IP`; anything else is a 404 that never reaches Go.
 */
export const proxy = (
  request: Request,
  env: Env,
  fetcher: (request: Request) => Promise<Response>
): Promise<Response> => Promise.resolve(new Response("not implemented: FR1-T6", { status: 500 }))

export const onRequest = ({ request, env }: { request: Request; env: Env }) =>
  proxy(request, env, (upstream) => fetch(upstream))
