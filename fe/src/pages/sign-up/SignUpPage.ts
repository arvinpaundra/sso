import {
  AccountExists,
  Email,
  Name,
  NewPassword,
  Unexpected,
  type SendLinkRequest,
  type SignUpRequest
} from "@sso/contract"
import { Command, Component, UiSchema, Validation } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Effect, Option, Redacted, Schema } from "effect"
import { brandFor } from "../../brands.ts"
import { SsoClient } from "../../api/SsoClient.ts"
import { CheckYourEmail } from "../../components/CheckYourEmail.ts"
import { GoogleMark, Reference, SoloLayout, SplitLayout } from "../../components/Layouts.ts"
import { withQuery } from "../../navigation/AppNavigation.ts"
import { AssignLocation } from "../login/LoginPage.ts"

const decodeNewPassword = Schema.decodeUnknownOption(NewPassword)

/**
 * Name and email are checked with the contract's Schemas; the password is checked with NewPassword
 * once it is read out of its Redacted wrapper.
 */
export const SignUpForm = Validation.make({
  name: {
    required: "Enter your name.",
    rules: [Validation.Rule.fromSchema(Name, "Enter your name.")]
  },
  email: {
    required: "Enter a valid email address.",
    rules: [Validation.Rule.fromSchema(Email, "Enter a valid email address.")]
  },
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

export const SignUpMessage = UiSchema.TaggedEnum({
  UpdatedName: { value: Schema.String },
  UpdatedEmail: { value: Schema.String },
  UpdatedPassword: { value: Schema.Redacted(Schema.String) },
  SubmittedSignUp: {},
  ClickedContinueWithGoogle: {},
  ClickedUseDifferentEmail: {},
  ClickedSendNewLink: { email: Schema.String },
  ClickedTryAgain: {},
  SucceededSignUp: { email: Schema.String },
  RefusedSignUp: { refusal: AccountExists },
  SentNewLink: {},
  FailedRequest: { failure: Unexpected },
  CooldownEnded: {}
})

/** Creates the Account; the Auth Request is left out when the Person opened `sso` directly. */
export class SignUp extends Command.Service<SignUp>()("signup/SignUp", {
  args: {
    authRequestId: Schema.String,
    name: Schema.String,
    email: Schema.String,
    password: Schema.Redacted(Schema.String)
  },
  success: SignUpMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      return ({ authRequestId, name, email, password }) => {
        const request: SignUpRequest = {
          name,
          email,
          password: Redacted.value(password),
          ...(authRequestId === "" ? {} : { authRequestId })
        }

        return sso.signUp(request).pipe(
          Effect.match({
            onSuccess: (sent) => SignUpMessage.SucceededSignUp({ email: sent.email }),
            onFailure: (failure) =>
              failure._tag === "AccountExists"
                ? SignUpMessage.RefusedSignUp({ refusal: failure })
                : SignUpMessage.FailedRequest({ failure })
          })
        )
      }
    })
  )
}

/** Sends a new Confirmation Link to the email the Account was made with. */
export class SendNewLink extends Command.Service<SendNewLink>()("signup/SendNewLink", {
  args: {
    authRequestId: Schema.String,
    email: Schema.String
  },
  success: SignUpMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      return ({ authRequestId, email }) => {
        const request: SendLinkRequest = {
          email,
          ...(authRequestId === "" ? {} : { authRequestId })
        }

        return sso.sendLink(request).pipe(
          Effect.match({
            onSuccess: () => SignUpMessage.SentNewLink(),
            onFailure: (failure) => SignUpMessage.FailedRequest({ failure })
          })
        )
      }
    })
  )
}

/** The send button stays inactive for a minute after a send. */
const Cooldown = Command.make("signup/Cooldown", {}, () =>
  Effect.sleep("60 seconds").pipe(Effect.as(SignUpMessage.CooldownEnded())))

/** `/sign-up`: Create your account, then Check your email. */
export const SignUpPageNoDeps = Html.component({
  name: "SignUpPage",
  props: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String,
    email: Schema.String
  }),
  model: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String,
    form: SignUpForm.State,
    submitting: Schema.Boolean,
    sentTo: Schema.NullOr(Schema.String),
    noticeShown: Schema.Boolean,
    sendable: Schema.Boolean,
    failure: Schema.NullOr(Unexpected),
    refusal: Schema.NullOr(AccountExists)
  }),
  message: SignUpMessage
}).make({
  // The props seed the Model: a later change to them doesn't reach the page.
  init: ($) => ({
    authRequestId: $.props.authRequestId,
    clientId: $.props.clientId,
    form: SignUpForm.init({ name: "", email: $.props.email, password: Redacted.make("") }),
    submitting: false,
    sentTo: null,
    noticeShown: false,
    sendable: true,
    failure: null,
    refusal: null
  }),
  update: {
    UpdatedName: ($, { value }) =>
      $.evolve({
        form: (form) => SignUpForm.change(form, "name", value)
      }),
    UpdatedEmail: ($, { value }) =>
      $.evolve({
        form: (form) => SignUpForm.change(form, "email", value)
      }),
    UpdatedPassword: ($, { value }) =>
      $.evolve({
        form: (form) => SignUpForm.change(form, "password", value)
      }),
    SubmittedSignUp: ($) => {
      const form = SignUpForm.submit($.model.form)
      return Option.match(SignUpForm.validate(form).value, {
        // An invalid form sends nothing. The password is emptied; the name and email stay, and the errors show.
        onNone: () =>
          $.evolve({
            refusal: null,
            form: SignUpForm.submit(
              SignUpForm.init({
                name: $.model.form.values.name,
                email: $.model.form.values.email,
                password: Redacted.make("")
              })
            )
          }),
        onSome: ({ name, email, password }) =>
          $.model.submitting
            ? $.model
            : $.evolve({ form, submitting: true, failure: null, refusal: null })
              .run(SignUp.make({ authRequestId: $.model.authRequestId, name, email, password }))
      })
    },
    // The password is cleared and the name and email kept; the banner says why.
    RefusedSignUp: ($, { refusal }) =>
      $.evolve({
        submitting: false,
        refusal,
        form: SignUpForm.init({
          name: $.model.form.values.name,
          email: $.model.form.values.email,
          password: Redacted.make("")
        })
      }),
    ClickedContinueWithGoogle: ($) =>
      $.run(
        AssignLocation.make({
          url: withQuery("/login/google", { auth_request_id: $.model.authRequestId })
        })
      ),
    SucceededSignUp: ($, { email }) =>
      $.evolve({
        submitting: false,
        sentTo: email,
        noticeShown: false,
        sendable: true
      }),
    ClickedUseDifferentEmail: ($) =>
      $.evolve({
        sentTo: null,
        noticeShown: false,
        sendable: true,
        refusal: null,
        form: SignUpForm.init({
          name: $.model.form.values.name,
          email: "",
          password: Redacted.make("")
        })
      }),
    // The new link goes to the refused email, so the Check your email page shows that email.
    ClickedSendNewLink: ($, { email }) =>
      $.evolve({ sentTo: email, refusal: null, noticeShown: true, sendable: false })
        .run(SendNewLink.make({ authRequestId: $.model.authRequestId, email }), Cooldown.make()),
    SentNewLink: ($) => $.model,
    CooldownEnded: ($) =>
      $.evolve({ sendable: true }),
    FailedRequest: ($, { failure }) =>
      $.evolve({ submitting: false, failure }),
    ClickedTryAgain: ($) =>
      $.evolve({
        failure: null,
        sentTo: null,
        form: SignUpForm.init({
          name: $.model.form.values.name,
          email: $.model.form.values.email,
          password: Redacted.make("")
        })
      })
  },
  view: (h, model) => {
    const brand = brandFor(model.clientId)
    const failure = model.failure

    if (failure !== null) {
      return SoloLayout(h, {
        brand,
        children: [
          h.h1.class("h1").children("Something went wrong"),
          h.p.class("sub").children("We couldn't finish signing you in. Please try again in a minute."),
          h.button
            .attr("type", "button")
            .class("btn btn-primary")
            .on("click", SignUpMessage.ClickedTryAgain())
            .children("Try again"),
          Reference(h, failure.reference)
        ]
      })
    }

    if (model.sentTo !== null) {
      return CheckYourEmail(h, {
        brand,
        email: model.sentTo,
        noticeShown: model.noticeShown,
        sendable: model.sendable,
        onSend: SignUpMessage.ClickedSendNewLink({ email: model.sentTo }),
        onUseDifferentEmail: SignUpMessage.ClickedUseDifferentEmail()
      })
    }

    const fields = SignUpForm.validate(model.form).fields
    const nameError = fields.name._tag === "Invalid" ? fields.name.errors[0] : undefined
    const emailError = fields.email._tag === "Invalid" ? fields.email.errors[0] : undefined
    const passwordError = fields.password._tag === "Invalid" ? fields.password.errors[0] : undefined
    const query = { auth_request_id: model.authRequestId, client_id: model.clientId }
    const refusal = model.refusal

    // The links carry the refused email, not the one in the field now.
    const banner = refusal === null
      ? null
      : h.div.attr("role", "alert").class("alert alert-bad").children(
        refusal.state === "password"
          ? h.span.children(
            "This email already has an account. ",
            h.a
              .attr("href", withQuery("/login", { ...query, email: refusal.email }))
              .children("Sign in"),
            ", or ",
            h.a
              .attr("href", withQuery("/reset-password", { ...query, email: refusal.email }))
              .children("reset your password"),
            "."
          )
          : refusal.state === "google"
          ? h.span.children(
            "This email already has an account. It signs in with Google, so use Continue with Google below."
          )
          : h.span.children(
            "You already started creating an account with this email. Open the link we sent you, or ",
            h.button
              .attr("type", "button")
              .on("click", SignUpMessage.ClickedSendNewLink({ email: refusal.email }))
              .children("send a new link"),
            "."
          )
      )

    return SplitLayout(h, {
      brand,
      children: [
        h.div.class("head").children(
          h.h1.class("h1").children("Create your account"),
          brand === undefined
            ? h.p.class("sub").children("One account for every app.")
            : h.p.class("sub").children(
              "One account for every app. You'll continue to ",
              h.b.children(brand.name),
              " when you're done."
            )
        ),
        banner,
        h.form.attr("novalidate", "").on("submit", SignUpMessage.SubmittedSignUp()).class("form").children(
          h.div.class("field").children(
            h.label.attr("for", "name").children("Name"),
            h.input
              .attrs({
                id: "name",
                type: "text",
                placeholder: "Your name",
                "aria-invalid": nameError === undefined ? undefined : "true"
              })
              .value(model.form.values.name)
              .disabled(model.submitting)
              .on("input", ({ value }) => SignUpMessage.UpdatedName({ value })),
            nameError === undefined ? null : h.p.class("err").children(nameError)
          ),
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
              .on("input", ({ value }) => SignUpMessage.UpdatedEmail({ value })),
            emailError === undefined ? null : h.p.class("err").children(emailError)
          ),
          h.div.class("field").children(
            h.label.attr("for", "password").children("Password"),
            h.input
              .attrs({
                id: "password",
                type: "password",
                "aria-invalid": passwordError === undefined ? undefined : "true"
              })
              .value(Redacted.value(model.form.values.password))
              .disabled(model.submitting)
              .on("input", ({ value }) => SignUpMessage.UpdatedPassword({ value: Redacted.make(value) })),
            h.p.class("hint").children("At least 8 characters."),
            passwordError === undefined ? null : h.p.class("err").children(passwordError)
          ),
          model.submitting
            ? h.button
              .attr("type", "submit")
              .class("btn btn-primary btn-busy")
              .disabled(true)
              .children("Creating account…")
            : h.button.attr("type", "submit").class("btn btn-primary").children("Create account")
        ),
        h.div.class("or").children("or"),
        h.button
          .attr("type", "button")
          .class("gbtn")
          .on("click", SignUpMessage.ClickedContinueWithGoogle())
          .children(GoogleMark(h), "Continue with Google"),
        h.p.class("alt").children(
          "Already have an account? ",
          h.a.attr("href", withQuery("/login", query)).children("Sign in")
        )
      ]
    })
  }
})

export const SignUpPage = SignUpPageNoDeps.pipe(
  Component.provide([SignUp.layer, SendNewLink.layer, AssignLocation.layer])
)
