import {
  AccountExists,
  EmailNotConfirmed,
  LinkExpired,
  NotSignedIn,
  type SendLinkRequest,
  type SignUpRequest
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
let signUps: Array<SignUpRequest> = []
let tokens: Array<string> = []
let sentLinks: Array<SendLinkRequest> = []
let assigned: Array<string> = []

const fakeClient = (service: Partial<SsoClient["Service"]>) =>
  Layer.sync(SsoClient, () => {
    signUps = []
    tokens = []
    sentLinks = []
    return SsoClient.of({
      signIn: () => Effect.die("signIn not expected"),
      me: Effect.fail(new NotSignedIn({ message: "not signed in" })),
      googleOutcome: () => Effect.die("googleOutcome not expected"),
      signOut: () => Effect.die("signOut not expected"),
      signUp: (request) => {
        signUps.push(request)
        return Effect.succeed({ email: request.email.toLowerCase() })
      },
      confirmEmail: (token) => {
        tokens.push(token)
        return Effect.die("confirmEmail not expected")
      },
      sendLink: (request) => {
        sentLinks.push(request)
        return Effect.succeed({ email: request.email.toLowerCase() })
      },
      sendResetLink: () => Effect.die("sendResetLink not expected"),
      checkResetLink: () => Effect.die("checkResetLink not expected"),
      resetPassword: () => Effect.die("resetPassword not expected"),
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

const name = HtmlLocator.label("Name")
const email = HtmlLocator.label("Email")
const password = HtmlLocator.label("Password")
const createAccount = HtmlLocator.role("button", { name: "Create account" })
const sendNewLink = HtmlLocator.role("button", { name: "Send a new link" })
const useDifferentEmail = HtmlLocator.role("button", { name: "Use a different email" })
const createHeading = HtmlLocator.role("heading", { name: "Create your account" })
const checkHeading = HtmlLocator.role("heading", { name: "Check your email" })
const expiredHeading = HtmlLocator.role("heading", { name: "This link has expired" })
const notice = Locator.text("We sent a new link. It can take a minute to arrive.")

const fromVoca = "/sign-up?auth_request_id=ar1&client_id=voca"

const fillIn = (play: HtmlPlay.HtmlPlay<any, any, any, any>) =>
  Effect.gen(function*() {
    yield* play.type(name, "Ada Lovelace")
    yield* play.type(email, "ada@example.com")
    yield* play.type(password, "correct horse battery")
  })

// The button is inactive for 60 seconds after a send, then active again.
const wantInactiveForAMinute = (play: HtmlPlay.HtmlPlay<any, any, any, any>) =>
  Effect.gen(function*() {
    yield* play.expect(sendNewLink).toBeDisabled()

    yield* TestClock.adjust("59 seconds")
    yield* play.expect(sendNewLink).toBeDisabled()

    yield* TestClock.adjust("1 second")
    yield* play.expect(sendNewLink).toBeDisabled(false)
  })

it.layer(AppTest(fromVoca), { buildPerTest: true })("create your account, sent by a known app", (it) => {
  it.effect("names the app and shows the form, then Google", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(createHeading).toExist()
      yield* play.expect(Locator.text("One account for every app. You'll continue to")).toExist()
      yield* play.expect(Locator.text("Voca")).toExist()
      yield* play.expect(name).toHaveAttribute("placeholder", "Your name")
      yield* play.expect(email).toHaveAttribute("placeholder", "you@example.com")
      yield* play.expect(password).toExist()
      yield* play.expect(Locator.text("At least 8 characters.")).toExist()
      yield* play.expect(createAccount).toExist()
      yield* play.expect(Locator.text("Continue with Google")).toExist()
      yield* play.expect(Locator.text("Already have an account?")).toExist()
      yield* play
        .expect(HtmlLocator.role("link", { name: "Sign in" }))
        .toHaveAttribute("href", "/login?auth_request_id=ar1&client_id=voca")
    }))

  it.effect("shows field errors, keeps the name and email, empties the password and sends nothing", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(createAccount)

      yield* play.expect(Locator.text("Enter your name.")).toExist()
      yield* play.expect(Locator.text("Enter a valid email address.")).toExist()
      yield* play.expect(Locator.text("Use at least 8 characters.")).toExist()

      yield* play.type(name, "Ada Lovelace")
      yield* play.type(email, "ada@example")
      yield* play.type(password, "1234567")
      yield* play.click(createAccount)

      yield* play.expect(Locator.text("Enter your name.")).toBeAbsent()
      yield* play.expect(Locator.text("Enter a valid email address.")).toExist()
      yield* play.expect(Locator.text("Use at least 8 characters.")).toExist()
      yield* play.expect(name).toHaveValue("Ada Lovelace")
      yield* play.expect(email).toHaveValue("ada@example")
      yield* play.expect(password).toHaveValue("")

      assert.strictEqual(signUps.length, 0)
    }))

  it.effect("refuses a blank name", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* fillIn(play)
      yield* play.type(name, "   ")
      yield* play.click(createAccount)

      yield* play.expect(Locator.text("Enter your name.")).toExist()
      assert.strictEqual(signUps.length, 0)
    }))

  it.effect("creates the account with the Auth Request and shows Check your email", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* fillIn(play)
      yield* play.click(createAccount)

      yield* play.expect(checkHeading).toExist()
      yield* play.expect(Locator.text("ada@example.com")).toExist()
      yield* play.expect(Locator.text("Open it within 24 hours to finish creating your account.")).toExist()
      yield* play.expect(sendNewLink).toBeDisabled(false)
      yield* play.expect(useDifferentEmail).toExist()

      assert.deepStrictEqual(signUps, [{
        authRequestId: "ar1",
        name: "Ada Lovelace",
        email: "ada@example.com",
        password: "correct horse battery"
      }])
    }))

  it.effect("sends a new link, shows the notice and waits a minute before the next", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* fillIn(play)
      yield* play.click(createAccount)
      yield* play.expect(checkHeading).toExist()

      yield* play.click(sendNewLink)

      yield* play.expect(notice).toExist()
      assert.deepStrictEqual(sentLinks, [{ authRequestId: "ar1", email: "ada@example.com" }])

      yield* wantInactiveForAMinute(play)
    }))

  it.effect("goes back to the form with the name filled in", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* fillIn(play)
      yield* play.click(createAccount)
      yield* play.expect(checkHeading).toExist()

      yield* play.click(useDifferentEmail)

      yield* play.expect(createHeading).toExist()
      yield* play.expect(name).toHaveValue("Ada Lovelace")
    }))
})

it.layer(AppTest(fromVoca, { signUp: () => Effect.never }), { buildPerTest: true })(
  "create your account, pressed",
  (it) => {
    it.effect("shows the busy button, inactive", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* fillIn(play)
        yield* play.click(createAccount)

        yield* play.expect(HtmlLocator.role("button", { name: "Creating account…" })).toBeDisabled()
      }))
  }
)

// The banner over the form: its whole text, and what is in it.
const banner = HtmlLocator.role("alert")
const bannerLinks = Locator.tag("a").pipe(Locator.inside(banner))
const bannerLink = (linkName: string) => HtmlLocator.role("link", { name: linkName }).pipe(Locator.inside(banner))
const bannerSendNewLink = HtmlLocator.role("button", { name: "send a new link" }).pipe(Locator.inside(banner))

// Go's answer to a sign-up with an email that already has an Account.
const refusing = (state: AccountExists["state"]): Partial<SsoClient["Service"]> => ({
  signUp: (request) => {
    signUps.push(request)
    return Effect.fail(new AccountExists({ message: "exists", email: "ada@example.com", state }))
  }
})

// On the form, the name and email as typed, and the password empty.
const wantFormKept = (play: HtmlPlay.HtmlPlay<any, any, any, any>) =>
  Effect.gen(function*() {
    yield* play.expect(createHeading).toExist()
    yield* play.expect(name).toHaveValue("Ada Lovelace")
    yield* play.expect(email).toHaveValue("ada@example.com")
    yield* play.expect(password).toHaveValue("")
    yield* play.expect(Locator.text("Use at least 8 characters.")).toBeAbsent()
    yield* play.expect(createAccount).toBeDisabled(false)
  })

it.layer(AppTest(fromVoca, refusing("password")), { buildPerTest: true })(
  "create your account, email has an account with a password",
  (it) => {
    it.effect("says so over the form and links to sign in and reset for the same app, with the email", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* fillIn(play)
        yield* play.click(createAccount)

        yield* play.expect(banner).toHaveText("This email already has an account. Sign in, or reset your password.")
        yield* play
          .expect(bannerLink("Sign in"))
          .toHaveAttribute("href", "/login?auth_request_id=ar1&client_id=voca&email=ada%40example.com")
        yield* play
          .expect(bannerLink("reset your password"))
          .toHaveAttribute("href", "/reset-password?auth_request_id=ar1&client_id=voca&email=ada%40example.com")

        yield* wantFormKept(play)
        assert.strictEqual(signUps.length, 1)
        assert.deepStrictEqual(sentLinks, [])
      }))

    it.effect("keeps the links on the refused email while another is typed", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* fillIn(play)
        yield* play.click(createAccount)
        yield* play.type(email, "grace@example.com")

        yield* play
          .expect(bannerLink("Sign in"))
          .toHaveAttribute("href", "/login?auth_request_id=ar1&client_id=voca&email=ada%40example.com")
      }))

    it.effect("drops the banner when Create account is pressed again, even with a field wrong", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* fillIn(play)
        yield* play.click(createAccount)
        yield* play.expect(banner).toExist()

        yield* play.click(createAccount)

        yield* play.expect(Locator.text("Use at least 8 characters.")).toExist()
        yield* play.expect(banner).toBeAbsent()
        assert.strictEqual(signUps.length, 1)
      }))
  }
)

it.layer(
  AppTest(fromVoca, {
    signUp: (request) => {
      signUps.push(request)
      return signUps.length === 1
        ? Effect.fail(new AccountExists({ message: "exists", email: "ada@example.com", state: "password" }))
        : Effect.never
    }
  }),
  { buildPerTest: true }
)("create your account, pressed again after the banner", (it) => {
  it.effect("drops the banner while the next sign-up is sent", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* fillIn(play)
      yield* play.click(createAccount)
      yield* play.expect(banner).toExist()

      yield* play.type(email, "grace@example.com")
      yield* play.type(password, "correct horse battery")
      yield* play.click(createAccount)

      yield* play.expect(HtmlLocator.role("button", { name: "Creating account…" })).toBeDisabled()
      yield* play.expect(banner).toBeAbsent()
      assert.strictEqual(signUps.length, 2)
    }))
})

it.layer(AppTest(fromVoca, refusing("google")), { buildPerTest: true })(
  "create your account, email has an account that signs in with Google",
  (it) => {
    it.effect("points to Continue with Google, without links", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* fillIn(play)
        yield* play.click(createAccount)

        yield* play
          .expect(banner)
          .toHaveText("This email already has an account. It signs in with Google, so use Continue with Google below.")
        yield* play.expect(bannerLinks).toBeAbsent()
        yield* play.expect(bannerSendNewLink).toBeAbsent()

        yield* wantFormKept(play)
        assert.deepStrictEqual(sentLinks, [])
      }))
  }
)

it.layer(AppTest(fromVoca, refusing("unconfirmed")), { buildPerTest: true })(
  "create your account, email has an account that isn't confirmed",
  (it) => {
    it.effect("offers a new link and sends none by itself", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* fillIn(play)
        yield* play.click(createAccount)

        yield* play
          .expect(banner)
          .toHaveText(
            "You already started creating an account with this email. Open the link we sent you, or send a new link."
          )
        yield* play.expect(bannerLinks).toBeAbsent()

        yield* wantFormKept(play)
        assert.deepStrictEqual(sentLinks, [])
      }))

    it.effect("sends the new link to the refused email, shows Check your email and waits a minute", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* fillIn(play)
        yield* play.click(createAccount)
        yield* play.type(email, "grace@example.com")

        yield* play.click(bannerSendNewLink)

        yield* play.expect(checkHeading).toExist()
        yield* play.expect(Locator.text("ada@example.com")).toExist()
        yield* play.expect(notice).toExist()
        assert.deepStrictEqual(sentLinks, [{ authRequestId: "ar1", email: "ada@example.com" }])

        yield* wantInactiveForAMinute(play)
      }))

    it.effect("drops the banner when going back to the form for a different email", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* fillIn(play)
        yield* play.click(createAccount)
        yield* play.click(bannerSendNewLink)
        yield* play.click(useDifferentEmail)

        yield* play.expect(createHeading).toExist()
        yield* play.expect(name).toHaveValue("Ada Lovelace")
        yield* play.expect(banner).toBeAbsent()
      }))
  }
)

it.layer(AppTest("/sign-up", refusing("password")), { buildPerTest: true })(
  "create your account, email has an account, opened directly",
  (it) => {
    it.effect("links with the email only", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* fillIn(play)
        yield* play.click(createAccount)

        yield* play.expect(bannerLink("Sign in")).toHaveAttribute("href", "/login?email=ada%40example.com")
        yield* play
          .expect(bannerLink("reset your password"))
          .toHaveAttribute("href", "/reset-password?email=ada%40example.com")
      }))
  }
)

it.layer(AppTest("/login?auth_request_id=ar1&client_id=voca&email=ada%40example.com"), { buildPerTest: true })(
  "sign in, opened from the banner",
  (it) => {
    it.effect("shows the sign-in page for the same app with the email filled in", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* play.expect(HtmlLocator.role("heading", { name: "Welcome back" })).toExist()
        yield* play.expect(Locator.text("Voca")).toExist()
        yield* play.expect(email).toHaveValue("ada@example.com")
      }))
  }
)

it.layer(AppTest("/sign-up"), { buildPerTest: true })("create your account, opened directly", (it) => {
  it.effect("sends no Auth Request", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(Locator.text("Voca")).toBeAbsent()

      yield* fillIn(play)
      yield* play.click(createAccount)

      yield* play.expect(checkHeading).toExist()
      assert.deepStrictEqual(signUps, [{
        name: "Ada Lovelace",
        email: "ada@example.com",
        password: "correct horse battery"
      }])
    }))
})

it.layer(
  AppTest("/confirm-email", {
    confirmEmail: (token) => {
      tokens.push(token)
      return Effect.succeed({ redirect: "https://sso.example.com/authorize/callback?id=ar1" })
    }
  }, "tok1"),
  { buildPerTest: true }
)("confirm email", (it) => {
  it.effect("sends the link's token and goes where the answer says", () =>
    Effect.gen(function*() {
      yield* HtmlPlay.make(App, appProps)

      yield* until(() => assigned.length > 0, "navigation")

      assert.deepStrictEqual(tokens, ["tok1"])
      assert.deepStrictEqual(assigned, ["https://sso.example.com/authorize/callback?id=ar1"])
    }))
})

it.layer(
  AppTest("/confirm-email", {
    confirmEmail: (token) => {
      tokens.push(token)
      return Effect.fail(new LinkExpired({ message: "expired", email: "ada@example.com" }))
    }
  }, "tok1"),
  { buildPerTest: true }
)("link expired", (it) => {
  it.effect("shows the email and sends a new link", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(expiredHeading).toExist()
      yield* play.expect(Locator.text("Confirmation links work once, for 24 hours. Send yourself a new one.")).toExist()
      yield* play.expect(email).toHaveValue("ada@example.com")

      yield* play.click(sendNewLink)

      yield* play.expect(checkHeading).toExist()
      yield* play.expect(notice).toExist()
      assert.deepStrictEqual(sentLinks, [{ email: "ada@example.com" }])
      assert.deepStrictEqual(assigned, [])
    }))
})

it.layer(
  AppTest("/confirm-email", {
    confirmEmail: () => Effect.fail(new LinkExpired({ message: "expired", email: null }))
  }, "never-sent"),
  { buildPerTest: true }
)("link expired, unknown token", (it) => {
  it.effect("leaves the email empty", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(expiredHeading).toExist()
      yield* play.expect(email).toHaveValue("")
    }))
})

it.layer(
  AppTest("/login?auth_request_id=ar1&client_id=voca", {
    signIn: () => Effect.fail(new EmailNotConfirmed({ message: "not confirmed", email: "ada@example.com" }))
  }),
  { buildPerTest: true }
)("confirm your email first", (it) => {
  it.effect("sends a new link, shows the notice and waits a minute before the next", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(email, "ada@example.com")
      yield* play.type(password, "correct horse battery")
      yield* play.click(HtmlLocator.role("button", { name: "Sign in" }))
      yield* play.expect(HtmlLocator.role("heading", { name: "Confirm your email first" })).toExist()

      yield* play.click(sendNewLink)

      yield* play.expect(notice).toExist()
      assert.deepStrictEqual(sentLinks, [{ authRequestId: "ar1", email: "ada@example.com" }])

      yield* wantInactiveForAMinute(play)
    }))
})
