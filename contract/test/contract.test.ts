import { describe, expect, test } from "bun:test"
import { Exit, Schema } from "effect"
import { OpenApi } from "effect/http-api"
import { SsoApi } from "../src/api.ts"
import { Email, Password } from "../src/signIn.ts"
import { Name, NewPassword } from "../src/signUp.ts"
import { LookUpAccountsRequest } from "../src/accounts.ts"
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
      "patch /api/me",
      "post /api/accounts/lookup",
      "post /api/confirm-email",
      "post /api/confirmation-links",
      "post /api/reset-links",
      "post /api/reset-links/check",
      "post /api/reset-password",
      "post /api/sign-in",
      "post /api/sign-out",
      "post /api/sign-up"
    ])
  })

  test.each([
    ["email", Email, ["ada@example.com", "a.b+c@sub.example.co"], ["", "ada", "ada@example", "a b@example.com", `${"a".repeat(250)}@x.io`]],
    ["password", Password, ["x", "a".repeat(72), "é".repeat(36)], ["", "a".repeat(73), "é".repeat(37)]],
    ["name", Name, ["Ada", "Ada Lovelace", "a".repeat(100)], ["", "   ", "a".repeat(101)]],
    ["new password", NewPassword, ["a".repeat(8), "é".repeat(8), "a".repeat(72), "😀".repeat(8)], ["", "a".repeat(7), "😀".repeat(7), "a".repeat(73), "é".repeat(37)]]
  ] as const)("%s", (_, schema, valid, invalid) => {
    for (const v of valid) expect(ok(schema, v)).toBe(true)
    for (const v of invalid) expect(ok(schema, v)).toBe(false)
  })

  test("a look-up takes 1 to 200 subjects", () => {
    const request = (count: number) => ({ subjects: Array.from({ length: count }, () => "acc_a") })

    expect(ok(LookUpAccountsRequest, request(0))).toBe(false)
    expect(ok(LookUpAccountsRequest, request(1))).toBe(true)
    expect(ok(LookUpAccountsRequest, request(200))).toBe(true)
    expect(ok(LookUpAccountsRequest, request(201))).toBe(false)
  })
})
