import { Command, Component, UiSchema } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Unexpected } from "@sso/contract"
import { Cause, Option, Schema } from "effect"
import { AsyncResult } from "effect/reactivity"
import { brandFor } from "../../brands.ts"
import { AccountCard } from "../../components/AccountCard.ts"
import { SoloLayout } from "../../components/Layouts.ts"
import { AppNavigation } from "../../navigation/AppNavigation.ts"
import { Me } from "../../queries/Me.ts"
import { SignedOutPage } from "./SignedOutPage.ts"
import { SignOut } from "./SignOut.ts"
import { SignOutFailed } from "./SignOutFailed.ts"

const Props = Schema.Struct({ signOutRequestId: Schema.String, clientId: Schema.String })

const Model = Schema.Struct({
  signOutRequestId: Schema.String,
  clientId: Schema.String,
  expired: Schema.Boolean,
  submitting: Schema.Boolean,
  failure: Schema.NullOr(Unexpected)
})

export const SignOutPageMessage = UiSchema.TaggedEnum({
  ClickedSignOut: {},
  ClickedSignOutAgain: {},
  ClickedCancel: {},
  SucceededSignOut: {},
  ExpiredSignOut: {},
  FailedSignOut: { failure: Unexpected }
})

const SignOutPageNoDeps = Html.component({
  name: "SignOutPage",
  props: Props,
  model: Model,
  message: SignOutPageMessage,
  // `Me` takes no args; `undefined` would disable the query, so it gets an empty object.
  queries: { me: { query: Me, args: () => ({}) } }
}).make({
  init: ($) => ({
    signOutRequestId: $.props.signOutRequestId,
    clientId: $.props.clientId,
    expired: false,
    submitting: false,
    failure: null
  }),
  update: {
    ClickedSignOut: ($) =>
      $.model.submitting
        ? $.model
        : $.evolve({ submitting: true, failure: null })
          .run(SignOut.make({ signOutRequestId: $.model.signOutRequestId })),
    // The expired request is gone, so the fresh confirmation signs out without it.
    ClickedSignOutAgain: ($) =>
      $.evolve({ expired: false, signOutRequestId: "" })
        .run(
          AppNavigation.SignOut.push({
            search: {
              sign_out_request_id: "",
              client_id: $.model.clientId
            }
          }).pipe(Command.asNoop)
        ),
    ClickedCancel: ($) => $.run(AppNavigation.Home.push().pipe(Command.asNoop)),
    SucceededSignOut: ($) => $.model,
    ExpiredSignOut: ($) => $.evolve({ submitting: false, expired: true }),
    FailedSignOut: ($, { failure }) => $.evolve({ submitting: false, failure })
  },
  view: (h, model) => {
    const brand = brandFor(model.clientId)

    return AsyncResult.match(h.queries.me, {
      onInitial: () => h.div.children(),
      onFailure: (failure) =>
        Option.match(Cause.findErrorOption(failure.cause), {
          onNone: () => SignOutFailed(h, { brand, reference: "" }),
          onSome: (error) =>
            error._tag === "NotSignedIn"
              ? SignedOutPage(h, { key: "signed-out", props: { clientId: model.clientId } })
              : SignOutFailed(h, { brand, reference: error.reference })
        }),
      onSuccess: ({ value: account }) => {
        if (model.failure !== null) {
          return SignOutFailed(h, { brand, reference: model.failure.reference })
        }

        if (model.expired) {
          return SoloLayout(h, {
            brand,
            children: [
              h.h1.class("h1").children("This page has expired"),
              h.p.class("sub").children(
                "For your security, sign-out pages expire after a while. You're still signed in."
              ),
              h.button
                .attr("type", "button")
                .class("btn btn-primary")
                .on("click", SignOutPageMessage.ClickedSignOutAgain())
                .children("Sign out")
            ]
          })
        }

        return SoloLayout(h, {
          brand,
          children: [
            h.h1.class("h1").children("Sign out of every app?"),
            h.p.class("sub").children(
              "You'll be signed out here and in every app you used in this browser."
            ),
            AccountCard(h, account),
            model.submitting
              ? h.button.attr("type", "button").class("btn btn-primary btn-busy").disabled(true).children("Signing out…")
              : h.button
                .attr("type", "button")
                .class("btn btn-primary")
                .on("click", SignOutPageMessage.ClickedSignOut())
                .children("Sign out"),
            h.button
              .attr("type", "button")
              .class("btn btn-secondary")
              .disabled(model.submitting)
              .on("click", SignOutPageMessage.ClickedCancel())
              .children("Cancel")
          ]
        })
      }
    })
  }
})

/** `/sign-out`: the Person confirms signing out of every app, or cancels. */
export const SignOutPage = SignOutPageNoDeps.pipe(Component.provide([Me.layer, SignOut.layer]))
