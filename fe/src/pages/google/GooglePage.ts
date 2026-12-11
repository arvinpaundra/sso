import { Command, Component, UiSchema } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Schema } from "effect"
import { AsyncResult } from "effect/reactivity"
import { brandFor } from "../../brands.ts"
import { SoloLayout } from "../../components/Layouts.ts"
import { GoogleOutcomeQuery } from "../../queries/GoogleOutcome.ts"
import { AppNavigation, withQuery } from "../../navigation/AppNavigation.ts"

export const GoogleMessage = UiSchema.TaggedEnum({
  ClickedBackToSignIn: {},
  ClickedSignInWithPassword: { email: Schema.String }
})

/** `/google`: the page Go sends a person to when their Google sign-in didn't finish. */
export const GooglePageNoDeps = Html.component({
  name: "GooglePage",
  props: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String
  }),
  model: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String
  }),
  message: GoogleMessage,
  queries: {
    outcome: {
      query: GoogleOutcomeQuery,
      args: ({ props }) => (props.authRequestId === "" ? undefined : { authRequestId: props.authRequestId })
    }
  }
}).make({
  init: ($) => ({
    authRequestId: $.props.authRequestId,
    clientId: $.props.clientId
  }),
  update: {
    // The Auth Request goes back with the Client, so the Person still returns to the app.
    ClickedBackToSignIn: ($) =>
      $.run(
        AppNavigation.Login.push({
          search: {
            auth_request_id: $.model.authRequestId,
            client_id: $.model.clientId
          }
        }).pipe(Command.asNoop)
      ),
    ClickedSignInWithPassword: ($, { email }) =>
      $.run(
        AppNavigation.Login.push({
          search: {
            auth_request_id: $.model.authRequestId,
            client_id: $.model.clientId,
            email
          }
        }).pipe(Command.asNoop)
      )
  },
  view: (h, model) => {
    const brand = brandFor(model.clientId)
    const backToSignIn = h.button
      .attr("type", "button")
      .class("btn btn-primary")
      .on("click", GoogleMessage.ClickedBackToSignIn())

    return AsyncResult.match(h.queries.outcome, {
      onInitial: () => h.div.children(),
      onFailure: () =>
        SoloLayout(h, {
          brand,
          children: [
            h.h1.class("h1").children("Something went wrong"),
            h.p.class("sub").children("We couldn't finish signing you in. Please try again in a minute."),
            backToSignIn.children("Try again")
          ]
        }),
      onSuccess: ({ value: outcome }) => {
        if (outcome._tag === "Cancelled") {
          return SoloLayout(h, {
            brand,
            children: [
              h.h1.class("h1").children("Sign-in cancelled"),
              h.p.class("sub").children("You left Google before it finished. Nothing was changed."),
              backToSignIn.children("Try again")
            ]
          })
        }

        if (outcome._tag === "EmailNotVerified") {
          return SoloLayout(h, {
            brand,
            children: [
              h.h1.class("h1").children("We couldn't verify your email"),
              h.p.class("sub").children(
                "The email on your Google account, ",
                h.b.children(outcome.email),
                ", isn't verified yet. Verify it with Google, or sign in with an email and password."
              ),
              backToSignIn.children("Back to sign in")
            ]
          })
        }

        const query = { auth_request_id: model.authRequestId, client_id: model.clientId, email: outcome.email }
        return SoloLayout(h, {
          brand,
          children: [
            h.h1.class("h1").children("This email already has an account"),
            h.p.class("sub").children(
              h.b.children(outcome.email),
              " already has an account that signs in with a password. Sign in with your email and password instead."
            ),
            h.button
              .attr("type", "button")
              .class("btn btn-primary")
              .on("click", GoogleMessage.ClickedSignInWithPassword({ email: outcome.email }))
              .children("Sign in with password"),
            h.a.attr("href", withQuery("/reset-password", query)).class("alt").children("Forgot password?")
          ]
        })
      }
    })
  }
})

export const GooglePage = GooglePageNoDeps.pipe(
  Component.provide([GoogleOutcomeQuery.layer])
)
