import {
  AuthRequestExpired,
  Email,
  EmailNotConfirmed,
  InvalidCredentials,
  TooManyAttempts,
  Unexpected,
  type SendLinkRequest,
  type SignInRequest
} from "@sso/contract"
import { Command, Component, UiSchema, Validation } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Effect, Option, Redacted, Schema } from "effect"
import { brandFor } from "../../brands.ts"
import { SsoClient } from "../../api/SsoClient.ts"
import { NewLinkNotice } from "../../components/CheckYourEmail.ts"
import { GoogleMark, SplitLayout, SoloLayout, Reference } from "../../components/Layouts.ts"
import { Navigation } from "../../navigation/Navigation.ts"
import { withQuery } from "../../navigation/AppNavigation.ts"

/** The failures the sign-in can end with, as the contract names them. */
export const SignInFailure = Schema.Union([
  InvalidCredentials,
  TooManyAttempts,
  EmailNotConfirmed,
  AuthRequestExpired,
  Unexpected
])

/** Email is checked with the contract's Schema; the password only has to be typed. */
export const SignInForm = Validation.make({
  email: {
    required: "Enter your email address.",
    rules: [Validation.Rule.fromSchema(Email, "Enter a valid email address.")]
  },
  password: {
    value: Schema.Redacted(Schema.String),
    required: "Enter your password."
  }
})

export const LoginMessage = UiSchema.TaggedEnum({
  UpdatedEmail: { value: Schema.String },
  UpdatedPassword: { value: Schema.Redacted(Schema.String) },
  SubmittedSignIn: {},
  ClickedContinueWithGoogle: {},
  ClickedBackToSignIn: {},
  SucceededSignIn: { redirect: Schema.String },
  FailedSignIn: { failure: SignInFailure },
  ClickedSendNewLink: { email: Schema.String },
  SentNewLink: {},
  CooldownEnded: {},
  FailedSendNewLink: { failure: Unexpected }
})

/** Sends the sign-in to Go. The password leaves the browser here, and only here. */
export class SignIn extends Command.Service<SignIn>()("signin/SignIn", {
  args: {
    authRequestId: Schema.String,
    email: Schema.String,
    password: Schema.Redacted(Schema.String)
  },
  success: LoginMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      return ({ authRequestId, email, password }) => {
        // Without an Auth Request the person opened the sign-in directly, so the key is left out.
        const request: SignInRequest = {
          email,
          password: Redacted.value(password),
          ...(authRequestId === "" ? {} : { authRequestId })
        }

        return sso.signIn(request).pipe(
          Effect.match({
            onSuccess: ({ redirect }) => LoginMessage.SucceededSignIn({ redirect }),
            onFailure: (failure) => LoginMessage.FailedSignIn({ failure })
          })
        )
      }
    })
  )
}

/** Sends a new Confirmation Link to the Account's email, for the Person who hasn't confirmed it yet. */
export class SendNewLink extends Command.Service<SendNewLink>()("signin/SendNewLink", {
  args: {
    authRequestId: Schema.String,
    email: Schema.String
  },
  success: LoginMessage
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
            onSuccess: () => LoginMessage.SentNewLink(),
            onFailure: (failure) => LoginMessage.FailedSendNewLink({ failure })
          })
        )
      }
    })
  )
}

/** The send button stays inactive for a minute after a send. */
const Cooldown = Command.make("signin/Cooldown", {}, () =>
  Effect.sleep("60 seconds").pipe(Effect.as(LoginMessage.CooldownEnded())))

/** Moves the browser to a URL outside the app: the provider's callback, or `/login/google`. */
export class AssignLocation extends Command.Service<AssignLocation>()("signin/AssignLocation", {
  args: { url: Schema.String }
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const navigation = yield* Navigation
      return ({ url }) => navigation.assign(url)
    })
  )
}

export const LoginPageNoDeps = Html.component({
  name: "LoginPage",
  props: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String,
    email: Schema.String
  }),
  model: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String,
    form: SignInForm.State,
    submitting: Schema.Boolean,
    redirecting: Schema.Boolean,
    failure: Schema.NullOr(SignInFailure),
    noticeShown: Schema.Boolean,
    sendable: Schema.Boolean
  }),
  message: LoginMessage
}).make({
  // The props seed the Model: a later change to them doesn't reach the page.
  init: ($) => ({
    authRequestId: $.props.authRequestId,
    clientId: $.props.clientId,
    form: SignInForm.init({ email: $.props.email, password: Redacted.make("") }),
    submitting: false,
    redirecting: false,
    failure: null,
    noticeShown: false,
    sendable: true
  }),
  update: {
    UpdatedEmail: ($, { value }) =>
      $.evolve({
        form: (form) => SignInForm.change(form, "email", value)
      }),
    UpdatedPassword: ($, { value }) =>
      $.evolve({
        form: (form) => SignInForm.change(form, "password", value)
      }),
    SubmittedSignIn: ($) => {
      const form = SignInForm.submit($.model.form)
      return Option.match(SignInForm.validate(form).value, {
        // An invalid form sends nothing: the field errors show instead.
        onNone: () => $.evolve({ form }),
        onSome: ({ email, password }) =>
          $.model.submitting
            ? $.model
            : $.evolve({ form, submitting: true, failure: null })
              .run(SignIn.make({ authRequestId: $.model.authRequestId, email, password }))
      })
    },
    ClickedContinueWithGoogle: ($) =>
      $.evolve({ redirecting: true })
        .run(
          AssignLocation.make({
            url: withQuery("/login/google", { auth_request_id: $.model.authRequestId })
          })
        ),
    ClickedBackToSignIn: ($) =>
      $.evolve({
        failure: null,
        noticeShown: false,
        sendable: true,
        form: SignInForm.init({ email: $.model.form.values.email, password: Redacted.make("") })
      }),
    SucceededSignIn: ($, { redirect }) =>
      $.evolve({ submitting: false })
        .run(AssignLocation.make({ url: redirect })),
    // The password is cleared and the email kept; the banner says why.
    FailedSignIn: ($, { failure }) =>
      $.evolve({
        submitting: false,
        failure,
        noticeShown: false,
        sendable: true,
        form: SignInForm.init({ email: $.model.form.values.email, password: Redacted.make("") })
      }),
    ClickedSendNewLink: ($, { email }) =>
      $.evolve({ noticeShown: true, sendable: false })
        .run(SendNewLink.make({ authRequestId: $.model.authRequestId, email }), Cooldown.make()),
    SentNewLink: ($) => $.model,
    CooldownEnded: ($) =>
      $.evolve({ sendable: true }),
    FailedSendNewLink: ($, { failure }) =>
      $.evolve({ failure, noticeShown: false, sendable: true })
  },
  view: (h, model) => {
    const brand = brandFor(model.clientId)
    const failure = model.failure

    if (failure !== null && failure._tag === "EmailNotConfirmed") {
      return SoloLayout(h, {
        brand,
        children: [
          h.h1.class("h1").children("Confirm your email first"),
          h.p.class("sub").children(
            "We sent a link to ",
            h.b.children(failure.email),
            brand === undefined
              ? " when you created your account. Open it to finish, and you'll be signed in."
              : ` when you created your account. Open it to finish, and you'll be signed in to ${brand.name}.`
          ),
          model.noticeShown ? NewLinkNotice(h) : null,
          h.button
            .attr("type", "button")
            .class("btn btn-secondary")
            .disabled(!model.sendable)
            .on("click", LoginMessage.ClickedSendNewLink({ email: failure.email }))
            .children("Send a new link"),
          h.button
            .attr("type", "button")
            .class("back")
            .on("click", LoginMessage.ClickedBackToSignIn())
            .children("Back to sign in")
        ]
      })
    }

    if (failure !== null && (failure._tag === "AuthRequestExpired" || failure._tag === "Unexpected")) {
      return SoloLayout(h, {
        brand,
        children: [
          h.h1.class("h1").children("Something went wrong"),
          h.p.class("sub").children("We couldn't finish signing you in. Please try again in a minute."),
          h.button
            .attr("type", "button")
            .class("btn btn-primary")
            .on("click", LoginMessage.ClickedBackToSignIn())
            .children("Try again"),
          Reference(h, failure._tag === "Unexpected" ? failure.reference : "")
        ]
      })
    }

    const fields = SignInForm.validate(model.form).fields
    const emailError = fields.email._tag === "Invalid" ? fields.email.errors[0] : undefined
    const passwordError = fields.password._tag === "Invalid" ? fields.password.errors[0] : undefined
    const email = model.form.values.email
    const query = { auth_request_id: model.authRequestId, client_id: model.clientId, email }

    const banner = failure === null
      ? null
      : failure._tag === "InvalidCredentials"
      ? h.div.attr("role", "alert").class("alert alert-bad").children(
        h.span.children(
          "That email and password don't match. Try again, or ",
          h.a.attr("href", withQuery("/reset-password", query)).children("reset your password"),
          "."
        )
      )
      : failure._tag === "TooManyAttempts"
      ? h.div.attr("role", "alert").class("alert alert-bad").children(
        h.span.children(
          "Too many attempts. Wait 15 minutes, or ",
          h.a.attr("href", withQuery("/reset-password", query)).children("reset your password"),
          " to sign in now."
        )
      )
      : null

    return SplitLayout(h, {
      brand,
      children: [
        h.div.class("head").children(
          h.h1.class("h1").children("Welcome back"),
          brand === undefined
            ? h.p.class("sub").children("Sign in once to use every app.")
            : h.p.class("sub").children("Sign in to continue to ", h.b.children(brand.name), ".")
        ),
        banner,
        h.form.attr("novalidate", "").on("submit", LoginMessage.SubmittedSignIn()).class("form").children(
          h.div.class("field").children(
            h.label.attr("for", "email").children("Email"),
            h.input
              .attrs({
                id: "email",
                type: "email",
                placeholder: "you@example.com",
                "aria-invalid": emailError === undefined ? undefined : "true"
              })
              .value(email)
              .disabled(model.submitting)
              .on("input", ({ value }) => LoginMessage.UpdatedEmail({ value })),
            emailError === undefined ? null : h.p.class("err").children(emailError)
          ),
          h.div.class("field").children(
            h.div.class("lbl").children(
              h.label.attr("for", "password").children("Password"),
              h.a.attr("href", withQuery("/reset-password", query)).children("Forgot password?")
            ),
            h.input
              .attrs({
                id: "password",
                type: "password",
                "aria-invalid": passwordError === undefined ? undefined : "true"
              })
              .value(Redacted.value(model.form.values.password))
              .disabled(model.submitting)
              .on("input", ({ value }) => LoginMessage.UpdatedPassword({ value: Redacted.make(value) })),
            passwordError === undefined ? null : h.p.class("err").children(passwordError)
          ),
          model.submitting
            ? h.button.attr("type", "submit").class("btn btn-primary btn-busy").disabled(true).children("Signing in…")
            : h.button.attr("type", "submit").class("btn btn-primary").children("Sign in")
        ),
        h.div.class("or").children("or"),
        model.redirecting
          ? h.button
            .attr("type", "button")
            .class("gbtn")
            .disabled(true)
            .children(h.span.class("spin"), "Redirecting to Google…")
          : h.button
            .attr("type", "button")
            .class("gbtn")
            .on("click", LoginMessage.ClickedContinueWithGoogle())
            .children(GoogleMark(h), "Continue with Google"),
        h.p.class("alt").children(
          "New here? ",
          h.a.attr("href", withQuery("/sign-up", query)).children("Create an account")
        )
      ]
    })
  }
})

// The commands are provided here, so the page is complete for `App`. `Navigation` and
// `SsoClient` come from the entry module, as the app's platform services.
export const LoginPage = LoginPageNoDeps.pipe(
  Component.provide([SignIn.layer, AssignLocation.layer, SendNewLink.layer])
)
