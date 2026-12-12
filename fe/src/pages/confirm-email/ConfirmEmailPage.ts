import { Email, LinkExpired, Unexpected } from "@sso/contract"
import { Command, Component, UiSchema, Validation } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Effect, Option, Schema } from "effect"
import { SsoClient } from "../../api/SsoClient.ts"
import { CheckYourEmail } from "../../components/CheckYourEmail.ts"
import { Reference, SoloLayout } from "../../components/Layouts.ts"
import { Navigation } from "../../navigation/Navigation.ts"

/** The address on the expired link's form: checked the way sign-up checks it. */
export const LinkForm = Validation.make({
  email: {
    required: "Enter a valid email address.",
    rules: [Validation.Rule.fromSchema(Email, "Enter a valid email address.")]
  }
})

export const ConfirmEmailMessage = UiSchema.TaggedEnum({
  UpdatedEmail: { value: Schema.String },
  SubmittedSendLink: {},
  ClickedSendNewLink: { email: Schema.String },
  Redirecting: {},
  ExpiredLink: { email: Schema.NullOr(Schema.String) },
  SentNewLink: {},
  FailedRequest: { failure: Unexpected },
  CooldownEnded: {}
})

/**
 * Posts the token from the link's fragment and goes where the answer says. A link without a
 * token can't be used, so it is shown as expired.
 */
export class ConfirmEmail extends Command.Service<ConfirmEmail>()("confirm-email/ConfirmEmail", {
  success: ConfirmEmailMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      const navigation = yield* Navigation
      return () =>
        navigation.takeFragment.pipe(
          Effect.flatMap((token) =>
            token === ""
              ? Effect.fail(new LinkExpired({ message: "The link has no token.", email: null }))
              : sso.confirmEmail(token)
          ),
          Effect.tap(({ redirect }) => navigation.assign(redirect)),
          Effect.match({
            onSuccess: () => ConfirmEmailMessage.Redirecting(),
            onFailure: (failure) =>
              failure._tag === "LinkExpired"
                ? ConfirmEmailMessage.ExpiredLink({ email: failure.email })
                : ConfirmEmailMessage.FailedRequest({ failure })
          })
        )
    })
  )
}

/** Sends a new Confirmation Link to an address; no Auth Request, since the link was opened on its own. */
export class SendNewLink extends Command.Service<SendNewLink>()("confirm-email/SendNewLink", {
  args: { email: Schema.String },
  success: ConfirmEmailMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      return ({ email }) =>
        sso.sendLink({ email }).pipe(
          Effect.match({
            onSuccess: () => ConfirmEmailMessage.SentNewLink(),
            onFailure: (failure) => ConfirmEmailMessage.FailedRequest({ failure })
          })
        )
    })
  )
}

/** The send button stays inactive for a minute after a send. */
const Cooldown = Command.make("confirm-email/Cooldown", {}, () =>
  Effect.sleep("60 seconds").pipe(Effect.as(ConfirmEmailMessage.CooldownEnded())))

/** `/confirm-email#<token>`: opens a Confirmation Link, or shows that it has expired. */
export const ConfirmEmailPageNoDeps = Html.component({
  name: "ConfirmEmailPage",
  props: Schema.Struct({}),
  model: Schema.Struct({
    expired: Schema.Boolean,
    form: LinkForm.State,
    sentTo: Schema.NullOr(Schema.String),
    noticeShown: Schema.Boolean,
    sendable: Schema.Boolean,
    failure: Schema.NullOr(Unexpected)
  }),
  message: ConfirmEmailMessage
}).make({
  init: ($) =>
    $.set({
      expired: false,
      form: LinkForm.init({ email: "" }),
      sentTo: null,
      noticeShown: false,
      sendable: true,
      failure: null
    }).run(ConfirmEmail.make()),
  update: {
    UpdatedEmail: ($, { value }) =>
      $.evolve({
        form: (form) => LinkForm.change(form, "email", value)
      }),
    SubmittedSendLink: ($) => {
      const form = LinkForm.submit($.model.form)
      return Option.match(LinkForm.validate(form).value, {
        onNone: () => $.evolve({ form }),
        onSome: ({ email }) =>
          $.evolve({
            form,
            expired: false,
            sentTo: email,
            noticeShown: true,
            sendable: false
          }).run(SendNewLink.make({ email }), Cooldown.make())
      })
    },
    ClickedSendNewLink: ($, { email }) =>
      $.evolve({ noticeShown: true, sendable: false })
        .run(SendNewLink.make({ email }), Cooldown.make()),
    Redirecting: ($) => $.model,
    ExpiredLink: ($, { email }) =>
      $.evolve({
        expired: true,
        form: LinkForm.init({ email: email ?? "" })
      }),
    SentNewLink: ($) => $.model,
    CooldownEnded: ($) =>
      $.evolve({ sendable: true }),
    FailedRequest: ($, { failure }) =>
      $.evolve({ failure })
  },
  view: (h, model) => {
    if (model.failure !== null) {
      return SoloLayout(h, {
        brand: undefined,
        children: [
          h.h1.class("h1").children("Something went wrong"),
          h.p.class("sub").children("We couldn't finish signing you in. Please try again in a minute."),
          Reference(h, model.failure.reference)
        ]
      })
    }

    if (model.sentTo !== null) {
      return CheckYourEmail(h, {
        brand: undefined,
        email: model.sentTo,
        noticeShown: model.noticeShown,
        sendable: model.sendable,
        onSend: ConfirmEmailMessage.ClickedSendNewLink({ email: model.sentTo })
      })
    }

    // While the token is posted, and after a redirect, the page is empty.
    if (!model.expired) {
      return h.div.children()
    }

    const emailError = LinkForm.validate(model.form).fields.email
    const error = emailError._tag === "Invalid" ? emailError.errors[0] : undefined

    return SoloLayout(h, {
      brand: undefined,
      children: [
        h.h1.class("h1").children("This link has expired"),
        h.p.class("sub").children("Confirmation links work once, for 24 hours. Send yourself a new one."),
        h.form.attr("novalidate", "").on("submit", ConfirmEmailMessage.SubmittedSendLink()).class("form").children(
          h.div.class("field").children(
            h.label.attr("for", "email").children("Email"),
            h.input
              .attrs({
                id: "email",
                type: "email",
                placeholder: "you@example.com",
                "aria-invalid": error === undefined ? undefined : "true"
              })
              .value(model.form.values.email)
              .on("input", ({ value }) => ConfirmEmailMessage.UpdatedEmail({ value })),
            error === undefined ? null : h.p.class("err").children(error)
          ),
          h.button.attr("type", "submit").class("btn btn-primary").children("Send a new link")
        )
      ]
    })
  }
})

export const ConfirmEmailPage = ConfirmEmailPageNoDeps.pipe(
  Component.provide([ConfirmEmail.layer, SendNewLink.layer])
)
