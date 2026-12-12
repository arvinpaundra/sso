import { describe, expect, test } from "vitest"
import { proxy } from "../[[path]].ts"

const env = { API_ORIGIN: "http://go.internal:8000", ORIGIN_SECRET: "s3cret" }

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
    expect(seen[0]!.url).toBe("http://go.internal:8000/authorize?client_id=voca")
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

  test.each(["/", "/login", "/apix", "/authorize/other", "/keys/../admin", "/internal/metrics"])(
    "never forwards %s",
    async (path) => {
      const { seen, fetcher } = capture()

      const response = await proxy(new Request(`https://sso.example.com${path}`), env, fetcher)

      expect(response.status).toBe(404)
      expect(seen).toHaveLength(0)
    }
  )
})
