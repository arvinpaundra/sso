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
  "/callback/google",
  "/logout",
  "/account",
  "/account/unlink"
]

const allowed = (pathname: string): boolean =>
  allowList.some((entry) => (entry.endsWith("/") ? pathname.startsWith(entry) : pathname === entry))

/**
 * Forwards an allowed request to `API_ORIGIN` with `redirect: "manual"`, `X-Origin-Secret`,
 * and `X-Real-IP` from `CF-Connecting-IP`; anything else is a 404 that never reaches Go.
 */
export const proxy = (
  request: Request,
  env: Env,
  fetcher: (request: Request) => Promise<Response>
): Promise<Response> => {
  const url = new URL(request.url)
  if (!allowed(url.pathname)) {
    return Promise.resolve(new Response("Not found", { status: 404 }))
  }

  // The hop to the origin crosses the public internet, so it is refused unless it is HTTPS.
  if (!env.API_ORIGIN.startsWith("https://")) {
    return Promise.resolve(new Response("Bad gateway", { status: 502 }))
  }

  // The browser's own copies of these two headers are dropped: Go trusts only what this sets.
  const headers = new Headers(request.headers)
  headers.set("X-Origin-Secret", env.ORIGIN_SECRET)

  const clientIP = request.headers.get("CF-Connecting-IP")
  if (clientIP === null) {
    headers.delete("X-Real-IP")
  } else {
    headers.set("X-Real-IP", clientIP)
  }

  // A streamed body needs `duplex` in Node's fetch; Workers ignores it.
  const init = {
    method: request.method,
    headers,
    body: request.body,
    redirect: "manual",
    duplex: "half"
  } as RequestInit

  return fetcher(new Request(env.API_ORIGIN + url.pathname + url.search, init))
}

export const onRequest = ({ request, env }: { request: Request; env: Env }) =>
  proxy(request, env, (upstream) => fetch(upstream))
