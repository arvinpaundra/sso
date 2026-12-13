import { NotSignedIn, type SignOutRequest, SignOutRequestExpired } from "@sso/contract"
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
let signOuts: Array<SignOutRequest> = []
let assigned: Array<string> = []

const account = {
  name: "Ada Lovelace",
  email: "ada@example.com",
  pictureUrl: null
}

const fakeClient = (service: Partial<SsoClient["Service"]>) =>
  Layer.sync(SsoClient, () => {
    signOuts = []
    // Only what the sign-out pages call, so the fake holds as the client grows; a call to anything else fails.
    return SsoClient.of({
      me: Effect.succeed(account),
      signOut: (request) => {
        signOuts.push(request)
        return Effect.succeed({ redirect: "/signed-out" })
      },
      sendResetLink: () => Effect.die("sendResetLink not expected"),
      checkResetLink: () => Effect.die("checkResetLink not expected"),
      resetPassword: () => Effect.die("resetPassword not expected"),
      changeProfile: () => Effect.die("changeProfile not expected"),
      ...service
    } as SsoClient["Service"])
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

// The sign-out Command runs after the click returns; wait for it to reach Navigation.
const navigated = Effect.yieldNow.pipe(
  Effect.andThen(Effect.suspend(() => assigned.length > 0 ? Effect.void : Effect.fail("not navigated yet"))),
  Effect.retry({ times: 50 })
)

// The route the Router is on once a button has pushed it.
const routeIs = (tag: AppRoute["_tag"]) =>
  Effect.gen(function*() {
    const route = yield* Router.currentRoute(AppRoute)
    if (route._tag !== tag) return yield* Effect.fail(`on ${route._tag}, not ${tag} yet`)
    return route
  }).pipe(Effect.retry({ times: 50 }))

const signOut = HtmlLocator.role("button", { name: "Sign out" })
const signingOut = HtmlLocator.role("button", { name: "Signing out…" })
const cancel = HtmlLocator.role("button", { name: "Cancel" })
const signInAgain = HtmlLocator.role("button", { name: "Sign in again" })

const fromVoca = "/sign-out?sign_out_request_id=sor1&client_id=voca"

it.layer(AppTest(fromVoca), { buildPerTest: true })("confirm sign-out", (it) => {
  it.effect("asks to sign out of every app and shows the account and the brand", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "Sign out of every app?" })).toExist()
      yield* play.expect(Locator.text("You'll be signed out here and in every app you used in this browser.")).toExist()
      yield* play.expect(Locator.text("Ada Lovelace")).toExist()
      yield* play.expect(Locator.text("ada@example.com")).toExist()
      yield* play.expect(HtmlLocator.role("img", { name: "Voca" })).toExist()
      yield* play.expect(signOut).toExist()
      yield* play.expect(cancel).toExist()
    }))

  it.effect("signs out with the Sign-out Request and follows the redirect", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(signOut)

      yield* navigated
      assert.deepStrictEqual(signOuts, [{ signOutRequestId: "sor1" }])
      assert.deepStrictEqual(assigned, ["/signed-out"])
    }))

  it.effect("Cancel keeps the Person signed in and shows that", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(cancel)

      yield* routeIs("Home")
      yield* play.expect(HtmlLocator.role("heading", { name: "You're signed in" })).toExist()
      assert.deepStrictEqual(signOuts, [])
    }))
})

it.layer(
  AppTest(fromVoca, {
    signOut: (request) => {
      signOuts.push(request)
      return Effect.succeed({ redirect: "https://voca.example.com/signed-out?state=bye" })
    }
  }),
  { buildPerTest: true }
)("confirm sign-out, back to the app", (it) => {
  it.effect("goes to the address Go returns", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(signOut)

      yield* navigated
      assert.deepStrictEqual(assigned, ["https://voca.example.com/signed-out?state=bye"])
    }))
})

it.layer(
  AppTest(fromVoca, {
    signOut: (request) => {
      signOuts.push(request)
      return Effect.never
    }
  }),
  { buildPerTest: true }
)("confirm sign-out, pressed", (it) => {
  it.effect("reads Signing out… and makes both buttons inactive", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(signOut)

      yield* play.expect(signingOut).toExist()
      yield* play.expect(signingOut).toBeDisabled()
      yield* play.expect(cancel).toBeDisabled()
      assert.strictEqual(signOuts.length, 1)
    }))
})

it.layer(
  AppTest(fromVoca, {
    signOut: (request) => {
      signOuts.push(request)
      return request.signOutRequestId === undefined
        ? Effect.succeed({ redirect: "/signed-out" })
        : Effect.fail(new SignOutRequestExpired({ message: "expired" }))
    }
  }),
  { buildPerTest: true }
)("confirm sign-out, page expired", (it) => {
  it.effect("says the page expired and the Person is still signed in", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(signOut)

      yield* play.expect(HtmlLocator.role("heading", { name: "This page has expired" })).toExist()
      yield* play.expect(
        Locator.text("For your security, sign-out pages expire after a while. You're still signed in.")
      ).toExist()
      assert.deepStrictEqual(assigned, [])
    }))

  it.effect("Sign out shows a fresh confirmation, which signs out without the old request", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(signOut)
      yield* play.expect(HtmlLocator.role("heading", { name: "This page has expired" })).toExist()

      yield* play.click(signOut)

      yield* play.expect(HtmlLocator.role("heading", { name: "Sign out of every app?" })).toExist()
      assert.strictEqual(signOuts.length, 1)

      yield* play.click(signOut)

      yield* navigated
      assert.deepStrictEqual(signOuts, [{ signOutRequestId: "sor1" }, {}])
      assert.deepStrictEqual(assigned, ["/signed-out"])
    }))
})

it.layer(
  AppTest(fromVoca, { me: Effect.fail(new NotSignedIn({ message: "not signed in" })) }),
  { buildPerTest: true }
)("sign-out link while signed out", (it) => {
  it.effect("shows You're signed out", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "You're signed out" })).toExist()
      yield* play.expect(signOut).toBeAbsent()
    }))
})

it.layer(
  AppTest("/signed-out?client_id=voca", { me: Effect.fail(new NotSignedIn({ message: "not signed in" })) }),
  { buildPerTest: true }
)("signed out", (it) => {
  it.effect("says the Person is signed out of every app in this browser", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "You're signed out" })).toExist()
      yield* play.expect(Locator.text("You've been signed out of every app in this browser.")).toExist()
      yield* play.expect(signInAgain).toExist()
    }))

  it.effect("Sign in again opens the sign-in page with no Client", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(signInAgain)

      yield* routeIs("Home")
      yield* play.expect(HtmlLocator.role("heading", { name: "Welcome back" })).toExist()
      yield* play.expect(Locator.text("Sign in once to use every app.")).toExist()
      yield* play.expect(Locator.text("Voca")).toBeAbsent()
    }))
})

it.layer(AppTest("/"), { buildPerTest: true })("home, signed in", (it) => {
  it.effect("Sign out signs out with no confirmation", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "You're signed in" })).toExist()

      yield* play.click(signOut)

      yield* navigated
      assert.deepStrictEqual(signOuts, [{}])
      assert.deepStrictEqual(assigned, ["/signed-out"])
      yield* play.expect(HtmlLocator.role("heading", { name: "Sign out of every app?" })).toBeAbsent()
    }))
})
