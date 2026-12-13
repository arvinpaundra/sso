import { EmailNotConfirmed, InvalidCredentials, NotSignedIn, TooManyAttempts } from "@sso/contract"
import { Router } from "@effect/ui"
import { HtmlLocator, HtmlPlay } from "@effect/ui/html/testing"
import { Locator, TestHost } from "@effect/ui/testing"
import { it } from "@effect/vitest"
import { Effect, Layer } from "effect"
import { SsoClient } from "../../api/SsoClient.ts"
import { App, appProps } from "../../App.ts"
import { Navigation } from "../../navigation/Navigation.ts"
import { AppRoute } from "../../routes.ts"

const fakeClient = (service: Partial<SsoClient["Service"]>) =>
  Layer.succeed(SsoClient)(
    SsoClient.of({
      signIn: () => Effect.die("signIn not expected"),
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
  )

const fakeNavigation = Layer.succeed(Navigation)(
  Navigation.of({ assign: () => Effect.void, takeFragment: Effect.succeed("") })
)

const AppTest = (url: string, client: Partial<SsoClient["Service"]> = {}) =>
  Layer.mergeAll(
    Router.memory({ routes: AppRoute, url }),
    fakeClient(client),
    fakeNavigation,
    TestHost.layer()
  )

// The search of the sign-in page the Router is on, once a link has pushed it.
const signInSearch = Effect.gen(function*() {
  const route = yield* Router.currentRoute(AppRoute)
  if (route._tag !== "Login") return yield* Effect.fail("not on the sign-in page yet")
  return route.search
}).pipe(Effect.retry({ times: 50 }))

const email = HtmlLocator.label("Email")
const password = HtmlLocator.label("Password")
const signIn = HtmlLocator.role("button", { name: "Sign in" })
const tryAgain = HtmlLocator.role("button", { name: "Try again" })
const backToSignIn = HtmlLocator.role("button", { name: "Back to sign in" })

const signedInAccount = {
  name: "Ada Lovelace",
  email: "ada@example.com",
  pictureUrl: null
}

it.layer(AppTest("/", { me: Effect.succeed(signedInAccount) }), { buildPerTest: true })("home, signed in", (it) => {
  it.effect("shows the name and the email of the account", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "You're signed in" })).toExist()
      yield* play.expect(Locator.text("Ada Lovelace")).toExist()
      yield* play.expect(Locator.text("ada@example.com")).toExist()
    }))
})

it.layer(AppTest("/"), { buildPerTest: true })("home, signed out", (it) => {
  it.effect("shows the sign-in page with no brand", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "Welcome back" })).toExist()
      yield* play.expect(Locator.text("Sign in once to use every app.")).toExist()
      yield* play.expect(Locator.text("Voca")).toBeAbsent()
    }))
})

it.layer(
  AppTest("/google?auth_request_id=ar1&client_id=voca", {
    googleOutcome: () => Effect.succeed({ _tag: "Cancelled" } as const)
  }),
  { buildPerTest: true }
)("Google, sign-in cancelled", (it) => {
  it.effect("offers to try again with the same Auth Request and Client", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "Sign-in cancelled" })).toExist()
      yield* play.expect(Locator.text("You left Google before it finished.")).toExist()

      yield* play.click(tryAgain)

      yield* play.expect(HtmlLocator.role("heading", { name: "Welcome back" })).toExist()
      const search = yield* signInSearch
      if (search.auth_request_id !== "ar1" || search.client_id !== "voca") {
        return yield* Effect.die(`sign-in link lost its params: ${JSON.stringify(search)}`)
      }
    }))
})

it.layer(
  AppTest("/google?auth_request_id=ar1&client_id=voca", {
    googleOutcome: () => Effect.succeed({ _tag: "EmailNotVerified", email: "ada@example.com" } as const)
  }),
  { buildPerTest: true }
)("Google, email not verified", (it) => {
  it.effect("shows the email and goes back to sign in with the same Auth Request and Client", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(HtmlLocator.role("heading", { name: "We couldn't verify your email" })).toExist()
      yield* play.expect(Locator.text("ada@example.com")).toExist()

      yield* play.click(backToSignIn)

      yield* play.expect(HtmlLocator.role("heading", { name: "Welcome back" })).toExist()
      const search = yield* signInSearch
      if (search.auth_request_id !== "ar1" || search.client_id !== "voca") {
        return yield* Effect.die(`sign-in link lost its params: ${JSON.stringify(search)}`)
      }
    }))
})

it.layer(
  AppTest("/login?auth_request_id=ar1&client_id=voca", {
    signIn: () => Effect.fail(new TooManyAttempts({ message: "too many attempts" }))
  }),
  { buildPerTest: true }
)("sign in, too many attempts", (it) => {
  it.effect("shows the locked banner", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(email, "ada@example.com")
      yield* play.type(password, "wrong")
      yield* play.click(signIn)

      yield* play.expect(Locator.text("Too many attempts. Wait 15 minutes")).toExist()
    }))
})

it.layer(
  AppTest("/login?auth_request_id=ar1&client_id=voca", {
    signIn: () => Effect.fail(new EmailNotConfirmed({ message: "not confirmed", email: "ada@example.com" }))
  }),
  { buildPerTest: true }
)("sign in, email not confirmed", (it) => {
  it.effect("asks the Person to confirm the email first", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(email, "ada@example.com")
      yield* play.type(password, "correct horse")
      yield* play.click(signIn)

      yield* play.expect(HtmlLocator.role("heading", { name: "Confirm your email first" })).toExist()
      yield* play.expect(Locator.text("ada@example.com")).toExist()
    }))
})

it.layer(AppTest("/error?reference=REF-9X&auth_request_id=ar1&client_id=voca"), { buildPerTest: true })(
  "something went wrong",
  (it) => {
    it.effect("shows the reference code and tries again with the same Auth Request", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* play.expect(HtmlLocator.role("heading", { name: "Something went wrong" })).toExist()
        yield* play.expect(Locator.text("REF-9X")).toExist()

        yield* play.click(tryAgain)

        yield* play.expect(HtmlLocator.role("heading", { name: "Welcome back" })).toExist()
        const search = yield* signInSearch
        if (search.auth_request_id !== "ar1" || search.client_id !== "voca") {
          return yield* Effect.die(`sign-in link lost its params: ${JSON.stringify(search)}`)
        }
      }))
  }
)

it.layer(AppTest("/error?reference=REF-9X&client_id=voca"), { buildPerTest: true })(
  "something went wrong, no Auth Request",
  (it) => {
    it.effect("tries again with no Auth Request in the link", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* play.click(tryAgain)

        yield* play.expect(HtmlLocator.role("heading", { name: "Welcome back" })).toExist()
        const search = yield* signInSearch
        if (search.auth_request_id !== "" || search.client_id !== "voca") {
          return yield* Effect.die(`unexpected sign-in link: ${JSON.stringify(search)}`)
        }
      }))
  }
)
