import { describe, expect, test } from "vitest"
import { proxy } from "../[[path]].ts"

const env = { API_ORIGIN: "https://origin.example.com", ORIGIN_SECRET: "s3cret" }

const capture = () => {
  const seen: Array<Request> = []
  const fetcher = (request: Request) => {
    seen.push(request)
    return Promise.resolve(new Response(null, { status: 302, headers: { Location: "/login?authRequestID=ar1" } }))
  }
  return { seen, fetcher }
}

describe("origin proxy", () => {
  test("forwards an allowed path with the secret, the client IP and manual redirects", async () => {
    const { seen, fetcher } = capture()
    const request = new Request("https://sso.example.com/authorize?client_id=voca", {
      headers: { "CF-Connecting-IP": "203.0.113.9", "X-Origin-Secret": "forged", "X-Real-IP": "10.0.0.1" }
    })

    const response = await proxy(request, env, fetcher)

    expect(response.status).toBe(302)
    expect(response.headers.get("Location")).toBe("/login?authRequestID=ar1")
    expect(seen).toHaveLength(1)
    expect(seen[0]!.url).toBe("https://origin.example.com/authorize?client_id=voca")
    expect(seen[0]!.redirect).toBe("manual")
    expect(seen[0]!.headers.get("X-Origin-Secret")).toBe("s3cret")
    expect(seen[0]!.headers.get("X-Real-IP")).toBe("203.0.113.9")
  })

  test("forwards /api/* and keeps the method and body", async () => {
    const { seen, fetcher } = capture()
    const request = new Request("https://sso.example.com/api/sign-in", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email: "ada@example.com" })
    })

    await proxy(request, env, fetcher)

    expect(seen[0]!.method).toBe("POST")
    expect(await seen[0]!.text()).toBe(JSON.stringify({ email: "ada@example.com" }))
  })

  test.each([
    ["DELETE", "/account"],
    ["POST", "/account/unlink"]
  ])("forwards %s %s with the Client's secret and proof", async (method, path) => {
    const { seen, fetcher } = capture()
    const request = new Request(`https://sso.example.com${path}`, {
      method,
      headers: { Authorization: "Basic dm9jYTpzZWNyZXQ=", "ID-Token": "a.b.c" }
    })

    await proxy(request, env, fetcher)

    expect(seen[0]!.method).toBe(method)
    expect(seen[0]!.headers.get("Authorization")).toBe("Basic dm9jYTpzZWNyZXQ=")
    expect(seen[0]!.headers.get("ID-Token")).toBe("a.b.c")
  })

  test.each(["/", "/login", "/account/other", "/apix", "/authorize/other", "/keys/../admin", "/internal/metrics"])(
    "never forwards %s",
    async (path) => {
      const { seen, fetcher } = capture()

      const response = await proxy(new Request(`https://sso.example.com${path}`), env, fetcher)

      expect(response.status).toBe(404)
      expect(seen).toHaveLength(0)
    }
  )

  test.each(["http://origin.example.com", "origin.example.com", ""])(
    "never forwards to an origin that isn't https: %s",
    async (origin) => {
      const { seen, fetcher } = capture()
      const request = new Request("https://sso.example.com/api/sign-in", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email: "ada@example.com", password: "secret" })
      })

      const response = await proxy(request, { ...env, API_ORIGIN: origin }, fetcher)

      expect(response.status).toBe(502)
      expect(seen).toHaveLength(0)
    }
  )
})
