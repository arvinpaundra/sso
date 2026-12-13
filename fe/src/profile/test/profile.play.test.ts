import { NotSignedIn, type ProfileChange, Unexpected } from "@sso/contract"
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
let changes: Array<ProfileChange> = []
let assigned: Array<string> = []

const account = {
  name: "Ada Lovelace",
  email: "ada@example.com",
  pictureUrl: null
}

const signedOut = new NotSignedIn({ message: "not signed in" })

const fakeClient = (service: Partial<SsoClient["Service"]>) =>
  Layer.sync(SsoClient, () => {
    changes = []
    // Only what these pages call, so the fake holds as the client grows; a call to anything else fails.
    return SsoClient.of({
      me: Effect.succeed(account),
      changeProfile: (change) => {
        changes.push(change)
        return Effect.succeed({ ...account, name: change.name })
      },
      ...service
    } as SsoClient["Service"])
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

// The save Command runs after the click returns; wait for it to reach Navigation.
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

const name = HtmlLocator.label("Name")
const email = HtmlLocator.label("Email")
const save = HtmlLocator.role("button", { name: "Save changes" })
const saving = HtmlLocator.role("button", { name: "Saving…" })
const cancel = HtmlLocator.role("button", { name: "Cancel" })
const editProfile = HtmlLocator.role("button", { name: "Edit profile" })
const signOut = HtmlLocator.role("button", { name: "Sign out" })
const signingOut = HtmlLocator.role("button", { name: "Signing out…" })
const alert = HtmlLocator.role("alert")
const status = HtmlLocator.role("status")

const signedInHeading = HtmlLocator.role("heading", { name: "You're signed in" })
const editHeading = HtmlLocator.role("heading", { name: "Edit profile" })
const signInHeading = HtmlLocator.role("heading", { name: "Welcome back" })

// ───── You're signed in ─────

it.layer(AppTest("/"), { buildPerTest: true })("home, profile card", (it) => {
  it.effect("shows the account with both icon buttons and no notice", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(signedInHeading).toExist()
      yield* play.expect(Locator.text("Every app signs you in with this account automatically.")).toExist()
      yield* play.expect(Locator.text("AL")).toExist()
      yield* play.expect(Locator.text("Ada Lovelace")).toExist()
      yield* play.expect(Locator.text("ada@example.com")).toExist()
      yield* play.expect(editProfile).toBeDisabled(false)
      yield* play.expect(signOut).toBeDisabled(false)
      yield* play.expect(status).toBeAbsent()
    }))

  it.effect("Edit profile opens the page", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(editProfile)

      yield* routeIs("Profile")
      yield* play.expect(editHeading).toExist()
    }))
})

it.layer(AppTest("/", { signOut: () => Effect.never }), { buildPerTest: true })("home, signing out", (it) => {
  it.effect("reads Signing out… and makes both icon buttons inactive", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.click(signOut)

      yield* play.expect(signingOut).toBeDisabled()
      yield* play.expect(editProfile).toBeDisabled()
      yield* play.expect(signOut).toBeAbsent()
    }))
})

it.layer(AppTest("/", {}, "profile-updated"), { buildPerTest: true })("home, after a save", (it) => {
  it.effect("says the profile was updated", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(signedInHeading).toExist()
      yield* play.expect(status).toHaveText("Your profile was updated.")
    }))
})

it.layer(AppTest("/", {}, "something-else"), { buildPerTest: true })("home, another fragment", (it) => {
  it.effect("shows no notice", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(editProfile).toExist()
      yield* play.expect(status).toBeAbsent()
    }))
})

// ───── Edit profile ─────

it.layer(AppTest("/profile"), { buildPerTest: true })("edit profile", (it) => {
  it.effect("shows the current details, with the email and Save changes inactive", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(editHeading).toExist()
      yield* play.expect(Locator.text("Every app shows these details the next time it signs you in.")).toExist()
      yield* play.expect(name).toHaveValue("Ada Lovelace")
      yield* play.expect(name).toHaveAttribute("placeholder", "Your name")
      yield* play.expect(name).toBeDisabled(false)
      yield* play.expect(email).toHaveValue("ada@example.com")
      yield* play.expect(email).toBeDisabled()
      yield* play.expect(Locator.text("Your email can't be changed.")).toExist()
      yield* play.expect(cancel).toBeDisabled(false)
      yield* play.expect(save).toBeDisabled()
      yield* play.expect(alert).toBeAbsent()
    }))

  it.effect("Save changes is active only while the name differs", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(name, "Ada King")
      yield* play.expect(save).toBeDisabled(false)

      yield* play.type(name, "Ada Lovelace")
      yield* play.expect(save).toBeDisabled()
    }))

  it.effect("Enter sends nothing while the name is unchanged", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.expect(name).toHaveValue("Ada Lovelace")
      yield* play.submit(name)

      yield* play.expect(save).toBeDisabled()
      assert.deepStrictEqual(changes, [])
      assert.deepStrictEqual(assigned, [])
    }))

  it.effect("saves the name without the spaces around it, then goes home with the notice", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(name, "  Ada King  ")
      yield* play.click(save)

      yield* navigated
      assert.deepStrictEqual(changes, [{ name: "Ada King" }])
      assert.deepStrictEqual(assigned, ["/#profile-updated"])
    }))

  it.effect("accepts 100 characters, not counting the spaces around them", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(name, ` ${"a".repeat(100)} `)
      yield* play.click(save)

      yield* navigated
      assert.deepStrictEqual(changes, [{ name: "a".repeat(100) }])
    }))

  for (
    const [typed, error] of [
      ["", "Enter your name."],
      ["   ", "Enter your name."],
      ["a".repeat(101), "Use at most 100 characters."]
    ] as const
  ) {
    it.effect(`refuses ${typed.length} characters with "${error}"`, () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* play.type(name, typed)
        yield* play.click(save)

        yield* play.expect(Locator.text(error)).toExist()
        yield* play.expect(name).toHaveAttribute("aria-invalid", "true")
        yield* play.expect(name).toHaveValue(typed)
        assert.deepStrictEqual(changes, [])

        yield* play.type(name, "Ada King")
        yield* play.click(save)

        yield* navigated
        assert.deepStrictEqual(changes, [{ name: "Ada King" }])
      }))
  }

  it.effect("Cancel changes nothing and goes home with no notice", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(name, "Ada King")
      yield* play.click(cancel)

      yield* routeIs("Home")
      yield* play.expect(signedInHeading).toExist()
      yield* play.expect(Locator.text("Ada Lovelace")).toExist()
      yield* play.expect(status).toBeAbsent()
      assert.deepStrictEqual(changes, [])
    }))
})

it.layer(AppTest("/profile", { changeProfile: () => Effect.never }), { buildPerTest: true })(
  "edit profile, saving",
  (it) => {
    it.effect("reads Saving… and makes every control inactive", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* play.type(name, "Ada King")
        yield* play.click(save)

        yield* play.expect(saving).toBeDisabled()
        yield* play.expect(name).toBeDisabled()
        yield* play.expect(name).toHaveValue("Ada King")
        yield* play.expect(cancel).toBeDisabled()
      }))
  }
)

it.layer(
  AppTest("/profile", {
    changeProfile: (change) => {
      changes.push(change)
      return changes.length === 1
        ? Effect.fail(new Unexpected({ message: "internal", reference: "7F3K-92QD" }))
        : Effect.succeed({ ...account, name: change.name })
    }
  }),
  { buildPerTest: true }
)("edit profile, saving failed", (it) => {
  it.effect("shows the banner and the reference, keeps the name and saves again", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(name, "Ada King")
      yield* play.click(save)

      yield* play.expect(alert).toHaveText(/We couldn't save your changes\. Please try again in a minute\./)
      yield* play.expect(alert).toHaveText(/Reference: 7F3K-92QD/)
      yield* play.expect(name).toHaveValue("Ada King")
      yield* play.expect(name).toBeDisabled(false)
      yield* play.expect(save).toBeDisabled(false)
      assert.deepStrictEqual(assigned, [])

      yield* play.click(save)

      yield* navigated
      assert.deepStrictEqual(changes, [{ name: "Ada King" }, { name: "Ada King" }])
      assert.deepStrictEqual(assigned, ["/#profile-updated"])
    }))
})

it.layer(
  AppTest("/profile", {
    changeProfile: () => Effect.fail(new Unexpected({ message: "no connection", reference: "" }))
  }),
  { buildPerTest: true }
)("edit profile, saving failed with no reference", (it) => {
  it.effect("shows the banner without a reference line", () =>
    Effect.gen(function*() {
      const play = yield* HtmlPlay.make(App, appProps)

      yield* play.type(name, "Ada King")
      yield* play.click(save)

      yield* play.expect(alert).toHaveText(/We couldn't save your changes\./)
      yield* play.expect(Locator.text("Reference:")).toBeAbsent()
    }))
})

it.layer(AppTest("/profile", { me: Effect.fail(signedOut) }), { buildPerTest: true })(
  "edit profile, opened while signed out",
  (it) => {
    it.effect("shows the sign-in page", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* play.expect(signInHeading).toExist()
        yield* play.expect(editHeading).toBeAbsent()
      }))
  }
)

it.layer(AppTest("/profile", { changeProfile: () => Effect.fail(signedOut) }), { buildPerTest: true })(
  "edit profile, saved after the sign-in ended",
  (it) => {
    it.effect("shows the sign-in page", () =>
      Effect.gen(function*() {
        const play = yield* HtmlPlay.make(App, appProps)

        yield* play.type(name, "Ada King")
        yield* play.click(save)

        yield* play.expect(signInHeading).toExist()
        yield* play.expect(editHeading).toBeAbsent()
        assert.deepStrictEqual(assigned, [])
      }))
  }
)
