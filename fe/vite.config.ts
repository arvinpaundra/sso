import { defineConfig } from "vite"

/** Locally Vite stands in for the Pages Function (ADR 25): the allow-list goes to Go on :8000. */
const go = "http://localhost:8000"

export default defineConfig({
  server: {
    proxy: Object.fromEntries(
      [
        "/api",
        "/authorize",
        "/oauth/token",
        "/userinfo",
        "/keys",
        "/.well-known/openid-configuration",
        "/login/google",
        "/callback/google"
      ].map((path) => [path, go])
    )
  }
})
