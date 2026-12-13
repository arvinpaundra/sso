import {
  NewPassword,
  Unexpected,
  type ResetPasswordRequest
} from "@sso/contract"
import { Command, Component, UiSchema, Validation } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Effect, Option, Redacted, Schema } from "effect"
import { brandFor } from "../../brands.ts"
import { SsoClient } from "../../api/SsoClient.ts"
import { Reference, SoloLayout } from "../../components/Layouts.ts"
import { withQuery } from "../../navigation/AppNavigation.ts"
import { Navigation } from "../../navigation/Navigation.ts"

const decodeNewPassword = Schema.decodeUnknownOption(NewPassword)

/** The new password is checked with NewPassword once it is read out of its Redacted wrapper. */
export const PasswordForm = Validation.make({
  password: {
    value: Schema.Redacted(Schema.String),
    required: "Use at least 8 characters.",
    rules: [
      [
        (password) => Option.isSome(decodeNewPassword(Redacted.value(password))),
        "Use at least 8 characters."
      ]
    ]
  }
})

export const NewPasswordMessage = UiSchema.TaggedEnum({
  TokenRead: { token: Schema.Redacted(Schema.String) },
  LinkChecked: { email: Schema.String },
  LinkExpired: {},
  UpdatedPassword: { value: Schema.Redacted(Schema.String) },
  SubmittedPassword: {},
  SucceededReset: { redirect: Schema.String },
  ClickedContinue: {},
  ClickedTryAgain: {},
  FailedRequest: { failure: Unexpected }
})

/** Reads the token from the link's fragment, which is then removed from the address. */
export class ReadToken extends Command.Service<ReadToken>()("new-password/ReadToken", {
  success: NewPasswordMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const navigation = yield* Navigation
      return () =>
        navigation.takeFragment.pipe(
          Effect.map((token) => NewPasswordMessage.TokenRead({ token: Redacted.make(token) }))
        )
    })
  )
}

/** Reads the link without using it up, and tells the Account's email. */
export class CheckLink extends Command.Service<CheckLink>()("new-password/CheckLink", {
  args: { token: Schema.Redacted(Schema.String) },
  success: NewPasswordMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      return ({ token }) =>
        sso.checkResetLink({ token: Redacted.value(token) }).pipe(
          Effect.match({
            onSuccess: ({ email }) => NewPasswordMessage.LinkChecked({ email }),
            onFailure: (failure) =>
              failure._tag === "ResetLinkExpired"
                ? NewPasswordMessage.LinkExpired()
                : NewPasswordMessage.FailedRequest({ failure })
          })
        )
    })
  )
}

/** Saves the new password, which ends every other sign-in, and answers where the Person goes next. */
export class ResetPassword extends Command.Service<ResetPassword>()("new-password/ResetPassword", {
  args: {
    token: Schema.Redacted(Schema.String),
    password: Schema.Redacted(Schema.String)
  },
  success: NewPasswordMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      return ({ token, password }) => {
        const request: ResetPasswordRequest = {
          token: Redacted.value(token),
          password: Redacted.value(password)
        }

        return sso.resetPassword(request).pipe(
          Effect.match({
            onSuccess: ({ redirect }) => NewPasswordMessage.SucceededReset({ redirect }),
            onFailure: (failure) =>
              failure._tag === "ResetLinkExpired"
                ? NewPasswordMessage.LinkExpired()
                : NewPasswordMessage.FailedRequest({ failure })
          })
        )
      }
    })
  )
}

/** Moves the browser to the URL the sign-in ends at. */
export class Continue extends Command.Service<Continue>()("new-password/Continue", {
  args: { url: Schema.String }
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const navigation = yield* Navigation
      return ({ url }) => navigation.assign(url)
    })
  )
}

/** `/new-password#<token>`: opens a Reset Link and takes the new password. */
export const NewPasswordPageNoDeps = Html.component({
  name: "NewPasswordPage",
  props: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String
  }),
  model: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String,
    token: Schema.Redacted(Schema.String),
    email: Schema.String,
    stage: Schema.Literals(["checking", "form", "changed", "expired"]),
    form: PasswordForm.State,
    submitting: Schema.Boolean,
    redirect: Schema.String,
    failure: Schema.NullOr(Unexpected)
  }),
  message: NewPasswordMessage
}).make({
  // The props seed the Model: a later change to them doesn't reach the page.
  init: ($) =>
    $.set({
      authRequestId: $.props.authRequestId,
      clientId: $.props.clientId,
      token: Redacted.make(""),
      email: "",
      stage: "checking",
      form: PasswordForm.init({ password: Redacted.make("") }),
      submitting: false,
      redirect: "",
      failure: null
    }).run(ReadToken.make()),
  update: {
    // A link without a token can't be used, so it is shown as expired without a check.
    TokenRead: ($, { token }) => {
      if (Redacted.value(token) === "") {
        return $.evolve({ stage: "expired" })
      }

      return $.evolve({ token }).run(CheckLink.make({ token }))
    },
    LinkChecked: ($, { email }) =>
      $.evolve({ email, stage: "form" }),
    LinkExpired: ($) =>
      $.evolve({ stage: "expired", submitting: false }),
    UpdatedPassword: ($, { value }) =>
      $.evolve({
        form: (form) => PasswordForm.change(form, "password", value)
      }),
    SubmittedPassword: ($) => {
      const form = PasswordForm.submit($.model.form)
      return Option.match(PasswordForm.validate(form).value, {
        // An invalid password sends nothing; the typed value stays so it can be fixed.
        onNone: () => $.evolve({ form }),
        onSome: ({ password }) =>
          $.model.submitting
            ? $.model
            : $.evolve({ form, submitting: true, failure: null })
              .run(ResetPassword.make({ token: $.model.token, password }))
      })
    },
    SucceededReset: ($, { redirect }) =>
      $.evolve({
        stage: "changed",
        submitting: false,
        redirect,
        form: PasswordForm.init({ password: Redacted.make("") })
      }),
    ClickedContinue: ($) =>
      $.run(Continue.make({ url: $.model.redirect })),
    FailedRequest: ($, { failure }) =>
      $.evolve({ submitting: false, failure }),
    // Before the email is known the link is checked again; after, the form comes back empty.
    ClickedTryAgain: ($) => {
      if ($.model.email === "") {
        return $.evolve({ failure: null, stage: "checking" })
          .run(CheckLink.make({ token: $.model.token }))
      }

      return $.evolve({
        failure: null,
        submitting: false,
        form: PasswordForm.init({ password: Redacted.make("") })
      })
    }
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
            .on("click", NewPasswordMessage.ClickedTryAgain())
            .children("Try again"),
          Reference(h, failure.reference)
        ]
      })
    }

    // While the token is checked the page is empty.
    if (model.stage === "checking") {
      return h.div.children()
    }

    if (model.stage === "expired") {
      return SoloLayout(h, {
        brand,
        children: [
          h.h1.class("h1").children("This link has expired"),
          h.p.class("sub").children("Reset links work once, for 1 hour."),
          h.a
            .attr("href", withQuery("/reset-password", query))
            .class("btn btn-primary")
            .children("Send a new link"),
          h.a.attr("href", withQuery("/login", query)).class("back").children("Back to sign in")
        ]
      })
    }

    if (model.stage === "changed") {
      const continues = brand !== undefined && model.redirect !== "/"

      return SoloLayout(h, {
        brand,
        children: [
          h.h1.class("h1").children("Password changed"),
          h.p.class("sub").children("You're signed in. We signed you out on every other browser and device."),
          h.button
            .attr("type", "button")
            .class("btn btn-primary")
            .on("click", NewPasswordMessage.ClickedContinue())
            .children(continues ? `Continue to ${brand.name}` : "Done")
        ]
      })
    }

    const fields = PasswordForm.validate(model.form).fields
    const passwordError = fields.password._tag === "Invalid" ? fields.password.errors[0] : undefined

    return SoloLayout(h, {
      brand,
      children: [
        h.h1.class("h1").children("Choose a new password"),
        h.p.class("sub").children("For ", h.b.children(model.email), "."),
        h.form.attr("novalidate", "").on("submit", NewPasswordMessage.SubmittedPassword()).class("form").children(
          h.div.class("field").children(
            h.label.attr("for", "password").children("New password"),
            h.input
              .attrs({
                id: "password",
                type: "password",
                "aria-invalid": passwordError === undefined ? undefined : "true"
              })
              .value(Redacted.value(model.form.values.password))
              .disabled(model.submitting)
              .on("input", ({ value }) => NewPasswordMessage.UpdatedPassword({ value: Redacted.make(value) })),
            h.p.class("hint").children("At least 8 characters."),
            passwordError === undefined ? null : h.p.class("err").children(passwordError)
          ),
          model.submitting
            ? h.button.attr("type", "submit").class("btn btn-primary btn-busy").disabled(true).children("Saving…")
            : h.button.attr("type", "submit").class("btn btn-primary").children("Save password")
        )
      ]
    })
  }
})

export const NewPasswordPage = NewPasswordPageNoDeps.pipe(
  Component.provide([ReadToken.layer, CheckLink.layer, ResetPassword.layer, Continue.layer])
)
