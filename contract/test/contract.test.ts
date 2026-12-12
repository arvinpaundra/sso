import { describe, expect, test } from "bun:test"
import { Exit, Schema } from "effect"
import { OpenApi } from "effect/http-api"
import { SsoApi } from "../src/api.ts"
import { Email, Password } from "../src/signIn.ts"
import committed from "../openapi.json"

const ok = (schema: Schema.Top, input: unknown) =>
  Exit.isSuccess(Schema.decodeUnknownExit(schema as Schema.Codec<unknown, unknown>)(input))

describe("contract", () => {
  test("openapi.json is up to date (run `bun run --cwd contract openapi`)", () => {
    expect(JSON.parse(JSON.stringify(OpenApi.fromApi(SsoApi)))).toEqual(committed)
  })

  test("routes", () => {
    const routes = Object.entries(OpenApi.fromApi(SsoApi).paths).flatMap(([path, item]) =>
      Object.keys(item as object).map((method) => `${method} ${path}`)
    )

    expect(routes.sort()).toEqual([
      "get /api/google-outcome",
      "get /api/me",
      "post /api/sign-in"
    ])
  })

  test.each([
    ["email", Email, ["ada@example.com", "a.b+c@sub.example.co"], ["", "ada", "ada@example", "a b@example.com", `${"a".repeat(250)}@x.io`]],
    ["password", Password, ["x", "a".repeat(72), "é".repeat(36)], ["", "a".repeat(73), "é".repeat(37)]]
  ] as const)("%s", (_, schema, valid, invalid) => {
    for (const v of valid) expect(ok(schema, v)).toBe(true)
    for (const v of invalid) expect(ok(schema, v)).toBe(false)
  })
})
