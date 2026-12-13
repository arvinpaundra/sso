import {
  type CheckResetLinkRequest,
  NotSignedIn,
  ResetLinkExpired,
  type ResetPasswordRequest,
  type SendResetLinkRequest,
  Unexpected
} from "@sso/contract"
import { Router } from "@effect/ui"
import { HtmlLocator, HtmlPlay } from "@effect/ui/html/testing"
import { Locator, TestHost } from "@effect/ui/testing"
import { assert, it } from "@effect/vitest"
import { Effect, Layer } from "effect"
import { TestClock } from "effect/testing"
import { SsoClient } from "../../api/SsoClient.ts"
import { App, appProps } from "../../App.ts"
import { Navigation } from "../../navigation/Navigation.ts"
import { AppRoute } from "../../routes.ts"

// What the fakes saw, reset by each test's fresh Layer.
let sentLinks: Array<SendResetLinkRequest> = []
let checked: Array<CheckResetLinkRequest> = []
let resets: Array<ResetPasswordRequest> = []
let assigned: Array<string> = []

const callback = "https://sso.example.com/authorize/callback?id=ar1"

const fakeClient = (service: Partial<SsoClient["Service"]>) =>
  Layer.sync(SsoClient, () => {
    sentLinks = []
    checked = []
    resets = []
    return SsoClient.of({
      signIn: () => Effect.die("signIn not expected"),
      me: Effect.fail(new NotSignedIn({ message: "not signed in" })),
      googleOutcome: () => Effect.die("googleOutcome not expected"),
      signOut: () => Effect.die("signOut not expected"),
      signUp: () => Effect.die("signUp not expected"),
      confirmEmail: () => Effect.die("confirmEmail not expected"),
      sendLink: () => Effect.die("sendLink not expected"),
      sendResetLink: (request) => {
        sentLinks.push(request)
        return Effect.succeed({ email: request.email.toLowerCase() })
      },
      checkResetLink: (request) => {
        checked.push(request)
        return Effect.succeed({ email: "ada@example.com" })
      },
      resetPassword: (request) => {
        resets.push(request)
        return Effect.succeed({ redirect: callback })
      },
      changeProfile: () => Effect.die("changeProfile not expected"),
      ...service
    })
  })

const fakeNavigation = (fragment: string) =>
  Layer.sync(Navigation, () => {
    assigned = []
    return Navigation.of({
      assign: (url) => Effect.sync(() => void assigned.push(url)),
      takeFragment: Effect.succeed(fragment)
    })
  })

const AppTest = (url: string, client: Partial<SsoClient["Service"]> = {}, fragment = "") =>
  Layer.mergeAll(
    Router.memory({ routes: AppRoute, url }),
    fakeClient(client),
    fakeNavigation(fragment),
    TestHost.layer()
  )

// Commands run after the step that started them; wait for one to reach a fake.
const until = (done: () => boolean, what: string) =>
  Effect.yieldNow.pipe(
    Effect.andThen(Effect.suspend(() => done() ? Effect.void : Effect.fail(`${what} not yet`))),
    Effect.retry({ times: 50 })
  )

const heading = (name: string) => HtmlLocator.role("heading", { name })
const button = (name: string) => HtmlLocator.role("button", { name })
const link = (name: string) => HtmlLocator.role("link", { name })

const email = HtmlLocator.label("Email")
const newPassword = HtmlLocator.label("New password")
const invalidEmail = Locator.text("Enter a valid email address.")
const shortPassword = Locator.text("Use at least 8 characters.")

const fromVoca = "/reset-password?auth_request_id=ar1&client_id=voca"
const linkFromVoca = "/new-password?auth_request_id=ar1&client_id=voca"
const signInForVoca = "/login?auth_request_id=ar1&client_id=voca"

const sendFor = (play: HtmlPlay.HtmlPlay<any, any, any, any>, address: string) =>
  Effect.gen(function*() {
    yield* play.type(email, address)
    yield* play.click(button("Send reset link"))
    yield* play.expect(heading("Check your email")).toExist()
  })

const save = (play: HtmlPlay.HtmlPlay<any, any, any, any>, password: string) =>
  Effect.gen(function*() {
    yield* play.expect(heading("Choose a new password")).toExist()
    yield* play.type(newPassword, password)
    yield* play.click(button("Save password"))
  })

it.layer(AppTest(signInForVoca), { buildPerTest: true })("forgot password", (it) => {
  it.effect("carries the app and the typed email to the reset page", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(email, "ada@example.com")

      yield* play
        .expect(link("Forgot password?"))
        .toHaveAttribute("href", `${fromVoca}&email=ada%40example.com`)
    }))
})

it.layer(AppTest(`${fromVoca}&email=ada%40example.com`), { buildPerTest: true })(
  "reset your password, with the typed email",
  (it) => {
    it.effect("fills in the email", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* play.expect(heading("Reset your password")).toExist()
        yield* play.expect(email).toHaveValue("ada@example.com")
      }))
  }
)

it.layer(AppTest(fromVoca), { buildPerTest: true })("reset your password, sent by a known app", (it) => {
  it.effect("shows the form", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(heading("Reset your password")).toExist()
      yield* play
        .expect(Locator.text("Enter your account's email. We'll send you a link to choose a new password."))
        .toExist()
      yield* play.expect(Locator.text("Voca")).toExist()
      yield* play.expect(email).toHaveAttribute("placeholder", "you@example.com")
      yield* play.expect(button("Send reset link")).toExist()
      yield* play.expect(link("Back to sign in")).toHaveAttribute("href", signInForVoca)
    }))

  it.effect("refuses an empty or invalid email and sends nothing", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(button("Send reset link"))
      yield* play.expect(invalidEmail).toExist()

      yield* play.type(email, "ada@example")
      yield* play.click(button("Send reset link"))
      yield* play.expect(invalidEmail).toExist()
      yield* play.expect(email).toHaveValue("ada@example")

      assert.strictEqual(sentLinks.length, 0)
    }))

  it.effect("sends the link with the Auth Request and shows Check your email", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* sendFor(play, "ada@example.com")

      yield* play.expect(Locator.text("ada@example.com")).toExist()
      yield* play.expect(Locator.text("has an account, we sent it a link. It works once, for 1 hour.")).toExist()
      yield* play.expect(link("Back to sign in")).toHaveAttribute("href", signInForVoca)

      assert.deepStrictEqual(sentLinks, [{ authRequestId: "ar1", email: "ada@example.com" }])
    }))

  it.effect("keeps Send again inactive for a minute after each send", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* sendFor(play, "ada@example.com")

      for (const sends of [1, 2]) {
        assert.strictEqual(sentLinks.length, sends)
        yield* play.expect(button("Send again")).toBeDisabled()

        yield* TestClock.adjust("59 seconds")
        yield* play.expect(button("Send again")).toBeDisabled()

        yield* TestClock.adjust("1 second")
        yield* play.expect(button("Send again")).toBeDisabled(false)

        yield* play.click(button("Send again"))
        yield* until(() => sentLinks.length === sends + 1, "send again")
      }

      assert.deepStrictEqual(sentLinks[2], { authRequestId: "ar1", email: "ada@example.com" })
    }))
})

it.layer(AppTest(fromVoca, { sendResetLink: () => Effect.never }), { buildPerTest: true })(
  "reset your password, pressed",
  (it) => {
    it.effect("shows the busy button, inactive", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* play.type(email, "ada@example.com")
        yield* play.click(button("Send reset link"))

        yield* play.expect(button("Sending…")).toBeDisabled()
      }))
  }
)

it.layer(
  AppTest(fromVoca, {
    sendResetLink: () => Effect.fail(new Unexpected({ message: "broken", reference: "7F3K-92QD" }))
  }),
  { buildPerTest: true }
)("reset your password, failed", (it) => {
  it.effect("shows the Reference code and goes back to the form", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(email, "ada@example.com")
      yield* play.click(button("Send reset link"))

      yield* play.expect(heading("Something went wrong")).toExist()
      yield* play.expect(Locator.text("7F3K-92QD")).toExist()

      yield* play.click(button("Try again"))

      yield* play.expect(heading("Reset your password")).toExist()
      yield* play.expect(email).toHaveValue("ada@example.com")
    }))
})

it.layer(AppTest("/reset-password"), { buildPerTest: true })("reset your password, opened directly", (it) => {
  it.effect("shows no app and sends no Auth Request", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(heading("Reset your password")).toExist()
      yield* play.expect(Locator.text("Voca")).toBeAbsent()

      yield* sendFor(play, "ada@example.com")

      assert.deepStrictEqual(sentLinks, [{ email: "ada@example.com" }])
    }))
})

it.layer(AppTest(linkFromVoca, {}, "tok1"), { buildPerTest: true })("choose a new password", (it) => {
  it.effect("shows the Account's email and the field", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(heading("Choose a new password")).toExist()
      yield* play.expect(Locator.text("ada@example.com")).toExist()
      yield* play.expect(newPassword).toHaveAttribute("type", "password")
      yield* play.expect(Locator.text("At least 8 characters.")).toExist()
      yield* play.expect(button("Save password")).toExist()

      assert.deepStrictEqual(checked, [{ token: "tok1" }])
      assert.strictEqual(resets.length, 0)
    }))

  it.effect("refuses a short password and sends nothing", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* save(play, "1234567")

      yield* play.expect(shortPassword).toExist()
      assert.strictEqual(resets.length, 0)
    }))

  it.effect("saves the password and continues to the app", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* save(play, "a new password")

      yield* play.expect(heading("Password changed")).toExist()
      yield* play
        .expect(Locator.text("You're signed in. We signed you out on every other browser and device."))
        .toExist()
      assert.deepStrictEqual(resets, [{ token: "tok1", password: "a new password" }])
      assert.deepStrictEqual(assigned, [])

      yield* play.click(button("Continue to Voca"))
      yield* until(() => assigned.length > 0, "navigation")

      assert.deepStrictEqual(assigned, [callback])
    }))
})

it.layer(AppTest(linkFromVoca, { resetPassword: () => Effect.never }, "tok1"), { buildPerTest: true })(
  "choose a new password, pressed",
  (it) => {
    it.effect("shows the busy button, inactive", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* save(play, "a new password")

        yield* play.expect(button("Saving…")).toBeDisabled()
      }))
  }
)

it.layer(
  AppTest(linkFromVoca, {
    resetPassword: () => Effect.fail(new Unexpected({ message: "broken", reference: "7F3K-92QD" }))
  }, "tok1"),
  { buildPerTest: true }
)("choose a new password, failed", (it) => {
  it.effect("shows the Reference code and goes back to the form", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* save(play, "a new password")

      yield* play.expect(heading("Something went wrong")).toExist()
      yield* play.expect(Locator.text("7F3K-92QD")).toExist()

      yield* play.click(button("Try again"))

      yield* play.expect(heading("Choose a new password")).toExist()
      yield* play.expect(Locator.text("ada@example.com")).toExist()
    }))
})

// Nowhere to continue to: the link had no app, or its app can't be returned to any more.
for (const url of ["/new-password", linkFromVoca]) {
  it.layer(
    AppTest(url, { resetPassword: () => Effect.succeed({ redirect: "/" }) }, "tok1"),
    { buildPerTest: true }
  )(`password changed, with nowhere to continue to, from ${url}`, (it) => {
    it.effect("reads Done and goes home", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* save(play, "a new password")
        yield* play.expect(heading("Password changed")).toExist()
        yield* play.expect(button("Continue to Voca")).toBeAbsent()

        yield* play.click(button("Done"))
        yield* until(() => assigned.length > 0, "navigation")

        assert.deepStrictEqual(assigned, ["/"])
      }))
  })
}

const expired = Effect.fail(new ResetLinkExpired({ message: "expired" }))

const wantExpired = (play: HtmlPlay.HtmlPlay<any, any, any, any>) =>
  Effect.gen(function*() {
    yield* play.expect(heading("This link has expired")).toExist()
    yield* play.expect(Locator.text("Reset links work once, for 1 hour.")).toExist()
    yield* play.expect(link("Send a new link")).toHaveAttribute("href", fromVoca)
    yield* play.expect(link("Back to sign in")).toHaveAttribute("href", signInForVoca)
  })

it.layer(AppTest(linkFromVoca, { checkResetLink: () => expired }, "tok1"), { buildPerTest: true })(
  "link expired",
  (it) => {
    it.effect("offers a new link for the same app", () =>
      Effect.gen(function*() {
        yield* wantExpired(yield* HtmlPlay.make(App, appProps))
      }))
  }
)

it.layer(AppTest(linkFromVoca, { resetPassword: () => expired }, "tok1"), { buildPerTest: true })(
  "link expired while the password was typed",
  (it) => {
    it.effect("shows the same page", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* save(play, "a new password")

        yield* wantExpired(play)
      }))
  }
)

it.layer(AppTest(linkFromVoca), { buildPerTest: true })("link with no token", (it) => {
  it.effect("is shown as expired and asks nothing", () =>
    Effect.gen(function*() {
      yield* wantExpired(yield* HtmlPlay.make(App, appProps))
      assert.strictEqual(checked.length, 0)
    }))
})
