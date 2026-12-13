import { Command, Component, UiSchema } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Unexpected } from "@sso/contract"
import { Schema } from "effect"
import { AsyncResult } from "effect/reactivity"
import { SoloLayout } from "../components/Layouts.ts"
import { Me } from "../queries/Me.ts"
import { LoginPage } from "./login/LoginPage.ts"
import { SignOut } from "./signout/SignOut.ts"
import { SignOutFailed } from "./signout/SignOutFailed.ts"

const Model = Schema.Struct({
  submitting: Schema.Boolean,
  failure: Schema.NullOr(Unexpected)
})

export const HomeMessage = UiSchema.TaggedEnum({
  ClickedSignOut: {},
  SucceededSignOut: {},
  ExpiredSignOut: {},
  FailedSignOut: { failure: Unexpected }
})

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
  init: () => ({ submitting: false, failure: null }),
  update: {
    ClickedSignOut: ($) =>
      $.model.submitting
        ? $.model
        : $.evolve({ submitting: true, failure: null }).run(SignOut.make({ signOutRequestId: "" })),
    SucceededSignOut: ($) => $.model,
    ExpiredSignOut: ($) => $.evolve({ submitting: false }),
    FailedSignOut: ($, { failure }) => $.evolve({ submitting: false, failure })
  },
  view: (h, model) =>
    AsyncResult.match(h.queries.me, {
      onInitial: () => h.div.children(),
      onFailure: () =>
        LoginPage(h, {
          key: "login",
          props: { authRequestId: "", clientId: "", email: "" }
        }),
      onSuccess: () =>
        model.failure !== null
          ? SignOutFailed(h, { brand: undefined, reference: model.failure.reference })
          : SoloLayout(h, {
            brand: undefined,
            children: [
              h.h1.class("h1").children("You're signed in"),
              h.p.class("sub").children("Every app signs you in with this account automatically."),
              h.p.children("not implemented: FR5-T2")
            ]
          })
    })
})

export const HomePage = HomePageNoDeps.pipe(Component.provide([Me.layer, SignOut.layer]))
