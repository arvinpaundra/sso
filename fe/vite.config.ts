import { defineConfig, loadEnv } from "vite"

/** Locally Vite stands in for the Pages Function: the allow-list goes to Go on :8000. */
const target = "http://localhost:8000"

/** The repo root, where the Go server's `.env` is too. */
const envDir = new URL("..", import.meta.url).pathname

export default defineConfig(({ mode }) => {
  // Go refuses every request without this secret.
  const { SSO_ORIGIN_SECRET = "" } = loadEnv(mode, envDir, "SSO_ORIGIN_SECRET")

  const go = {
    target,
    headers: { "X-Origin-Secret": SSO_ORIGIN_SECRET }
  }

  return {
    server: {
      proxy: Object.fromEntries(
        [
          "/api",
          "/authorize",
          "/oauth/token",
          "/userinfo",
          "/keys",
          "/.well-known/openid-configuration",
          "/logout",
          "/login/google",
          "/callback/google"
        ].map((path) => [path, go])
      )
    }
  }
})
