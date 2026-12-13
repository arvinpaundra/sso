import { AccountExists, InvalidCredentials, NotSignedIn, Unexpected } from "@sso/contract"
import { assert, it } from "@effect/vitest"
import { Effect, Layer } from "effect"
import { HttpClient, HttpClientRequest, HttpClientResponse } from "effect/http"
import { SsoClient } from "../SsoClient.ts"

/** The real client, with Go's answer to every request replaced by this one. */
const answering = (status: number, body: unknown) =>
  SsoClient.layerHttp.pipe(
    Layer.provide(
      Layer.succeed(HttpClient.HttpClient)(
        HttpClient.make((request) =>
          Effect.succeed(HttpClientResponse.fromWeb(request, Response.json(body, { status })))
        ).pipe(
          HttpClient.mapRequest(HttpClientRequest.prependUrl("http://sso.test"))
        )
      )
    )
  )

const signIn = Effect.gen(function*() {
  const sso = yield* SsoClient
  return yield* sso.signIn({ email: "ada@example.com", password: "wrong password" })
})

it.effect("an error the contract names reaches the page as a failure", () =>
  Effect.gen(function*() {
    const error = yield* Effect.flip(signIn)

    assert.instanceOf(error, InvalidCredentials)
  }).pipe(
    Effect.provide(answering(401, { _tag: "InvalidCredentials", message: "no match" }))
  ))

it.effect("a visitor who isn't signed in is a failure", () =>
  Effect.gen(function*() {
    const sso = yield* SsoClient
    const error = yield* Effect.flip(sso.me)

    assert.instanceOf(error, NotSignedIn)
  }).pipe(
    Effect.provide(answering(401, { _tag: "NotSignedIn", message: "not signed in" }))
  ))

it.effect("an answer the contract doesn't name is Unexpected, without a Reference code", () =>
  Effect.gen(function*() {
    const error = yield* Effect.flip(signIn)

    assert.instanceOf(error, Unexpected)
    assert.strictEqual((error as Unexpected).reference, "")
  }).pipe(
    Effect.provide(answering(400, { error: "bad request" }))
  ))

it.effect("a sign-up with an email that has an account is a failure that says which account", () =>
  Effect.gen(function*() {
    const sso = yield* SsoClient
    const error = yield* Effect.flip(
      sso.signUp({ name: "Ada Lovelace", email: "ada@example.com", password: "correct horse battery" })
    )

    assert.instanceOf(error, AccountExists)
    assert.strictEqual((error as AccountExists).state, "google")
    assert.strictEqual((error as AccountExists).email, "ada@example.com")
  }).pipe(
    Effect.provide(
      answering(409, { _tag: "AccountExists", message: "exists", email: "ada@example.com", state: "google" })
    )
  ))
