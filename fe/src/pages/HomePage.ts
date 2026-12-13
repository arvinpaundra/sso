import { Command, Component, UiSchema } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Unexpected } from "@sso/contract"
import { Effect, Schema } from "effect"
import { AsyncResult } from "effect/reactivity"
import { Icon, SoloLayout } from "../components/Layouts.ts"
import { ProfileCard } from "../components/ProfileCard.ts"
import { AppNavigation } from "../navigation/AppNavigation.ts"
import { Navigation } from "../navigation/Navigation.ts"
import { Me } from "../queries/Me.ts"
import { LoginPage } from "./login/LoginPage.ts"
import { SignOut } from "./signout/SignOut.ts"
import { SignOutFailed } from "./signout/SignOutFailed.ts"

const Model = Schema.Struct({
  submitting: Schema.Boolean,
  profileUpdated: Schema.Boolean,
  failure: Schema.NullOr(Unexpected)
})

export const HomeMessage = UiSchema.TaggedEnum({
  ClickedEditProfile: {},
  ClickedSignOut: {},
  SucceededSignOut: {},
  ExpiredSignOut: {},
  FailedSignOut: { failure: Unexpected },
  TookFragment: { profileUpdated: Schema.Boolean }
})

/** Reads the address's fragment once; a save of the profile comes back with `#profile-updated`. */
class TakeFragment extends Command.Service<TakeFragment>()("home/TakeFragment", {
  success: HomeMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const navigation = yield* Navigation
      return () =>
        navigation.takeFragment.pipe(
          Effect.map((fragment) => HomeMessage.TookFragment({ profileUpdated: fragment === "profile-updated" }))
        )
    })
  )
}

/**
 * `/`: "You're signed in" when the browser has a session, otherwise the sign-in page with
 * no Client.
 */
export const HomePageNoDeps = Html.component({
  name: "HomePage",
  model: Model,
  message: HomeMessage,
  // `Me` takes no args; `undefined` would disable the query, so it gets an empty object.
  queries: { me: { query: Me, args: () => ({}) } }
}).make({
  init: ($) =>
    $.set({ submitting: false, profileUpdated: false, failure: null }).run(TakeFragment.make()),
  update: {
    ClickedEditProfile: ($) => $.run(AppNavigation.Profile.push().pipe(Command.asNoop)),
    ClickedSignOut: ($) =>
      $.model.submitting
        ? $.model
        : $.evolve({ submitting: true, failure: null }).run(SignOut.make({ signOutRequestId: "" })),
    SucceededSignOut: ($) => $.model,
    ExpiredSignOut: ($) => $.evolve({ submitting: false }),
    FailedSignOut: ($, { failure }) => $.evolve({ submitting: false, failure }),
    TookFragment: ($, { profileUpdated }) => $.evolve({ profileUpdated })
  },
  view: (h, model) =>
    AsyncResult.match(h.queries.me, {
      onInitial: () => h.div.children(),
      onFailure: () =>
        LoginPage(h, {
          key: "login",
          props: { authRequestId: "", clientId: "", email: "" }
        }),
      onSuccess: ({ value: account }) =>
        model.failure !== null
          ? SignOutFailed(h, { brand: undefined, reference: model.failure.reference })
          : SoloLayout(h, {
            brand: undefined,
            wide: true,
            children: [
              h.div.class("head").children(
                h.h1.class("h1").children("You're signed in"),
                h.p.class("sub").children("Every app signs you in with this account automatically.")
              ),
              model.profileUpdated
                ? h.div.attr("role", "status").class("alert alert-info").children(
                  Icon(h, [h.path.attr("d", "M20 6 9 17l-5-5")]),
                  h.span.children("Your profile was updated.")
                )
                : null,
              ProfileCard(h, {
                account,
                signingOut: model.submitting,
                onEdit: HomeMessage.ClickedEditProfile(),
                onSignOut: HomeMessage.ClickedSignOut()
              })
            ]
          })
    })
})

export const HomePage = HomePageNoDeps.pipe(Component.provide([Me.layer, SignOut.layer, TakeFragment.layer]))
