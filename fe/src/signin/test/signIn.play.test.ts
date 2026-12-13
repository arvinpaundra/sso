import { NotSignedIn, InvalidCredentials, type SignInRequest } from "@sso/contract"
import { Router } from "@effect/ui"
import { HtmlLocator, HtmlPlay } from "@effect/ui/html/testing"
import { Locator, TestHost } from "@effect/ui/testing"
import { assert, it } from "@effect/vitest"
import { Effect, Layer } from "effect"
import { SsoClient } from "../../api/SsoClient.ts"
import { App, appProps } from "../../App.ts"
import { Navigation } from "../../navigation/Navigation.ts"
import { AppRoute } from "../../routes.ts"

// What the fakes saw, reset by each test's fresh Layer.
let signIns: Array<SignInRequest> = []
let assigned: Array<string> = []

const fakeClient = (service: Partial<SsoClient["Service"]>) =>
  Layer.sync(SsoClient, () => {
    signIns = []
    return SsoClient.of({
      signIn: (request) => {
        signIns.push(request)
        return Effect.die("signIn not expected")
      },
      me: Effect.fail(new NotSignedIn({ message: "not signed in" })),
      googleOutcome: () => Effect.die("googleOutcome not expected"),
      signOut: () => Effect.die("signOut not expected"),
      signUp: () => Effect.die("signUp not expected"),
      confirmEmail: () => Effect.die("confirmEmail not expected"),
      sendLink: () => Effect.die("sendLink not expected"),
      sendResetLink: () => Effect.die("sendResetLink not expected"),
      checkResetLink: () => Effect.die("checkResetLink not expected"),
      resetPassword: () => Effect.die("resetPassword not expected"),
      changeProfile: () => Effect.die("changeProfile not expected"),
      ...service
    })
  })

const fakeNavigation = Layer.sync(Navigation, () => {
  assigned = []
  return Navigation.of({
    assign: (url) => Effect.sync(() => void assigned.push(url)),
    takeFragment: Effect.succeed("")
  })
})

const AppTest = (url: string, client: Partial<SsoClient["Service"]> = {}) =>
  Layer.mergeAll(
    Router.memory({ routes: AppRoute, url }),
    fakeClient(client),
    fakeNavigation,
    TestHost.layer()
  )

// The sign-in Command runs after the click returns; wait for it to reach Navigation.
const navigated = Effect.yieldNow.pipe(
  Effect.andThen(Effect.suspend(() => assigned.length > 0 ? Effect.void : Effect.fail("not navigated yet"))),
  Effect.retry({ times: 50 })
)

const email = HtmlLocator.label("Email")
const password = HtmlLocator.label("Password")
const signIn = HtmlLocator.role("button", { name: "Sign in" })

const fromVoca = "/login?auth_request_id=ar1&client_id=voca"

it.layer(AppTest(fromVoca), { buildPerTest: true })("sign in, sent by a known app", (it) => {
  it.effect("names the app and shows the form", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "Welcome back" })).toExist()
      yield* play.expect(Locator.text("Sign in to continue to")).toExist()
      yield* play.expect(Locator.text("Voca")).toExist()
      yield* play.expect(email).toExist()
      yield* play.expect(password).toExist()
      yield* play.expect(signIn).toExist()
      yield* play.expect(Locator.text("Continue with Google")).toExist()
      yield* play.expect(Locator.text("Forgot password?")).toExist()
      yield* play.expect(Locator.text("Create an account")).toExist()
    }))

  it.effect("shows field errors and sends nothing", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(signIn)

      yield* play.expect(Locator.text("Enter your email address.")).toExist()
      yield* play.expect(Locator.text("Enter your password.")).toExist()

      yield* play.type(email, "ada@example")
      yield* play.click(signIn)

      yield* play.expect(Locator.text("Enter a valid email address.")).toExist()
      assert.deepStrictEqual(signIns, [])
    }))
})

it.layer(AppTest("/login"), { buildPerTest: true })("sign in, opened directly", (it) => {
  it.effect("shows no brand", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(Locator.text("Sign in once to use every app.")).toExist()
      yield* play.expect(Locator.text("Voca")).toBeAbsent()
    }))
})

it.layer(
  AppTest(fromVoca, {
    signIn: (request) => {
      signIns.push(request)
      return Effect.fail(new InvalidCredentials({ message: "invalid credentials" }))
    }
  }),
  { buildPerTest: true }
)("sign in, wrong password", (it) => {
  it.effect("shows the banner, keeps the email and clears the password", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(email, "ada@example.com")
      yield* play.type(password, "wrong")
      yield* play.click(signIn)

      yield* play.expect(Locator.text("That email and password don't match.")).toExist()
      yield* play.expect(email).toHaveValue("ada@example.com")
      yield* play.expect(password).toHaveValue("")
      assert.strictEqual(signIns.length, 1)
    }))
})

it.layer(
  AppTest(fromVoca, {
    signIn: (request) => {
      signIns.push(request)
      return Effect.succeed({ redirect: "/authorize/callback?id=ar1" })
    }
  }),
  { buildPerTest: true }
)("sign in, right password", (it) => {
  it.effect("sends the Auth Request and follows the redirect", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(email, "ada@example.com")
      yield* play.type(password, "correct horse")
      yield* play.click(signIn)

      yield* navigated
      assert.deepStrictEqual(signIns, [
        {
          authRequestId: "ar1",
          email: "ada@example.com",
          password: "correct horse"
        }
      ])
      assert.deepStrictEqual(assigned, ["/authorize/callback?id=ar1"])
    }))
})

it.layer(
  AppTest("/google?auth_request_id=ar1&client_id=voca", {
    googleOutcome: () => Effect.succeed({ _tag: "EmailHasPassword", email: "ada@example.com" } as const)
  }),
  { buildPerTest: true }
)("Google, email already has an account", (it) => {
  it.effect("offers the sign-in page with the email filled in", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "This email already has an account" })).toExist()

      yield* play.click(Locator.text("Sign in with password", { exact: true }))

      yield* play.expect(HtmlLocator.role("heading", { name: "Welcome back" })).toExist()
      yield* play.expect(email).toHaveValue("ada@example.com")
    }))
})

it.layer(AppTest("/invalid-link?reference=REF-7Q2K"), { buildPerTest: true })("invalid sign-in link", (it) => {
  it.effect("shows the reference code", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "This sign-in link isn't valid" })).toExist()
      yield* play.expect(Locator.text("REF-7Q2K")).toExist()
    }))
})
