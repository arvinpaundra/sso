import {
  Email,
  Unexpected,
  type SendResetLinkRequest
} from "@sso/contract"
import { Command, Component, UiSchema, Validation } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Effect, Option, Schema } from "effect"
import { brandFor } from "../../brands.ts"
import { SsoClient } from "../../api/SsoClient.ts"
import { Reference, SoloLayout, SplitLayout } from "../../components/Layouts.ts"
import { withQuery } from "../../navigation/AppNavigation.ts"

/** The address the reset link goes to: checked the way sign-in and sign-up check it. */
export const ResetForm = Validation.make({
  email: {
    required: "Enter a valid email address.",
    rules: [Validation.Rule.fromSchema(Email, "Enter a valid email address.")]
  }
})

export const ResetPasswordMessage = UiSchema.TaggedEnum({
  UpdatedEmail: { value: Schema.String },
  SubmittedResetLink: {},
  ClickedSendAgain: { email: Schema.String },
  ClickedTryAgain: {},
  SucceededSend: { email: Schema.String },
  FailedRequest: { failure: Unexpected },
  CooldownEnded: {}
})

/**
 * Sends a Reset Link to the address. The Auth Request is left out when the Person opened `sso`
 * directly, so the request carries no key for it.
 */
export class SendResetLink extends Command.Service<SendResetLink>()("reset-password/SendResetLink", {
  args: {
    authRequestId: Schema.String,
    email: Schema.String
  },
  success: ResetPasswordMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      return ({ authRequestId, email }) => {
        const request: SendResetLinkRequest = {
          email,
          ...(authRequestId === "" ? {} : { authRequestId })
        }

        return sso.sendResetLink(request).pipe(
          Effect.match({
            onSuccess: (sent) => ResetPasswordMessage.SucceededSend({ email: sent.email }),
            onFailure: (failure) => ResetPasswordMessage.FailedRequest({ failure })
          })
        )
      }
    })
  )
}

/** The send button stays inactive for a minute after a send. */
const Cooldown = Command.make("reset-password/Cooldown", {}, () =>
  Effect.sleep("60 seconds").pipe(Effect.as(ResetPasswordMessage.CooldownEnded())))

/** `/reset-password`: asks for the email a Reset Link goes to, then Check your email. */
export const ResetPasswordPageNoDeps = Html.component({
  name: "ResetPasswordPage",
  props: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String,
    email: Schema.String
  }),
  model: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String,
    form: ResetForm.State,
    submitting: Schema.Boolean,
    sentTo: Schema.NullOr(Schema.String),
    sendable: Schema.Boolean,
    failure: Schema.NullOr(Unexpected)
  }),
  message: ResetPasswordMessage
}).make({
  // The props seed the Model: a later change to them doesn't reach the page.
  init: ($) => ({
    authRequestId: $.props.authRequestId,
    clientId: $.props.clientId,
    form: ResetForm.init({ email: $.props.email }),
    submitting: false,
    sentTo: null,
    sendable: true,
    failure: null
  }),
  update: {
    UpdatedEmail: ($, { value }) =>
      $.evolve({
        form: (form) => ResetForm.change(form, "email", value)
      }),
    SubmittedResetLink: ($) => {
      const form = ResetForm.submit($.model.form)
      return Option.match(ResetForm.validate(form).value, {
        // An invalid form sends nothing: the field error shows instead.
        onNone: () => $.evolve({ form }),
        onSome: ({ email }) =>
          $.model.submitting
            ? $.model
            : $.evolve({ form, submitting: true, failure: null, sendable: false })
              .run(SendResetLink.make({ authRequestId: $.model.authRequestId, email }), Cooldown.make())
      })
    },
    ClickedSendAgain: ($, { email }) =>
      $.evolve({ sendable: false, failure: null })
        .run(SendResetLink.make({ authRequestId: $.model.authRequestId, email }), Cooldown.make()),
    SucceededSend: ($, { email }) =>
      $.evolve({
        submitting: false,
        sentTo: email
      }),
    CooldownEnded: ($) =>
      $.evolve({ sendable: true }),
    FailedRequest: ($, { failure }) =>
      $.evolve({ submitting: false, failure }),
    // The typed email stays, so the form comes back filled in.
    ClickedTryAgain: ($) =>
      $.evolve({
        failure: null,
        sentTo: null,
        submitting: false,
        form: ResetForm.init({ email: $.model.form.values.email })
      })
  },
  view: (h, model) => {
    const brand = brandFor(model.clientId)
    const failure = model.failure
    const query = { auth_request_id: model.authRequestId, client_id: model.clientId }

    if (failure !== null) {
      return SoloLayout(h, {
        brand,
        children: [
          h.h1.class("h1").children("Something went wrong"),
          h.p.class("sub").children("We couldn't finish signing you in. Please try again in a minute."),
          h.button
            .attr("type", "button")
            .class("btn btn-primary")
            .on("click", ResetPasswordMessage.ClickedTryAgain())
            .children("Try again"),
          Reference(h, failure.reference)
        ]
      })
    }

    if (model.sentTo !== null) {
      return SoloLayout(h, {
        brand,
        children: [
          h.h1.class("h1").children("Check your email"),
          h.p.class("sub").children(
            "If ",
            h.b.children(model.sentTo),
            " has an account, we sent it a link. It works once, for 1 hour."
          ),
          h.button
            .attr("type", "button")
            .class("btn btn-secondary")
            .disabled(!model.sendable)
            .on("click", ResetPasswordMessage.ClickedSendAgain({ email: model.sentTo }))
            .children("Send again"),
          h.a.attr("href", withQuery("/login", query)).class("back").children("Back to sign in")
        ]
      })
    }

    const fields = ResetForm.validate(model.form).fields
    const emailError = fields.email._tag === "Invalid" ? fields.email.errors[0] : undefined

    return SplitLayout(h, {
      brand,
      children: [
        h.div.class("head").children(
          h.h1.class("h1").children("Reset your password"),
          h.p.class("sub").children("Enter your account's email. We'll send you a link to choose a new password.")
        ),
        h.form.attr("novalidate", "").on("submit", ResetPasswordMessage.SubmittedResetLink()).class("form").children(
          h.div.class("field").children(
            h.label.attr("for", "email").children("Email"),
            h.input
              .attrs({
                id: "email",
                type: "email",
                placeholder: "you@example.com",
                "aria-invalid": emailError === undefined ? undefined : "true"
              })
              .value(model.form.values.email)
              .disabled(model.submitting)
              .on("input", ({ value }) => ResetPasswordMessage.UpdatedEmail({ value })),
            emailError === undefined ? null : h.p.class("err").children(emailError)
          ),
          model.submitting
            ? h.button.attr("type", "submit").class("btn btn-primary btn-busy").disabled(true).children("Sending…")
            : h.button.attr("type", "submit").class("btn btn-primary").children("Send reset link")
        ),
        h.a.attr("href", withQuery("/login", query)).class("back").children("Back to sign in")
      ]
    })
  }
})

export const ResetPasswordPage = ResetPasswordPageNoDeps.pipe(
  Component.provide([SendResetLink.layer])
)
