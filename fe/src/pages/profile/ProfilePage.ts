import { Command, Component, UiSchema } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Unexpected } from "@sso/contract"
import { Effect, Schema } from "effect"
import { AsyncResult } from "effect/reactivity"
import { SsoClient } from "../../api/SsoClient.ts"
import { Icon, SoloLayout } from "../../components/Layouts.ts"
import { AppNavigation } from "../../navigation/AppNavigation.ts"
import { Navigation } from "../../navigation/Navigation.ts"
import { Me } from "../../queries/Me.ts"
import { LoginPage } from "../login/LoginPage.ts"

/** Names are kept as typed; `null` until the Person types, when the Account's name is shown. */
const Model = Schema.Struct({
  name: Schema.NullOr(Schema.String),
  attempted: Schema.Boolean,
  submitting: Schema.Boolean,
  signedOut: Schema.Boolean,
  failure: Schema.NullOr(Unexpected)
})

export const ProfileMessage = UiSchema.TaggedEnum({
  UpdatedName: { value: Schema.String },
  // The Account's name comes with the message: a submit that changes nothing sends nothing.
  SubmittedChange: { accountName: Schema.String },
  ClickedCancel: {},
  SucceededChange: {},
  SignedOutChange: {},
  FailedChange: { failure: Unexpected }
})

/** The reason a name can't be saved, or `null` when it can. A blank name is one of spaces only. */
const nameError = (name: string): string | null => {
  const trimmed = name.trim()

  if (trimmed === "") return "Enter your name."

  if (trimmed.length > 100) return "Use at most 100 characters."

  return null
}

/**
 * Saves the name. A saved name reloads the whole app, so every page reads it again; the Person
 * goes back to the sign-in page when the session ended before the save.
 */
class ChangeProfile extends Command.Service<ChangeProfile>()("profile/ChangeProfile", {
  args: { name: Schema.String },
  success: ProfileMessage
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      const navigation = yield* Navigation
      return ({ name }) =>
        sso.changeProfile({ name }).pipe(
          Effect.tap(() => navigation.assign("/#profile-updated")),
          Effect.match({
            onSuccess: () => ProfileMessage.SucceededChange(),
            onFailure: (failure) =>
              failure._tag === "NotSignedIn"
                ? ProfileMessage.SignedOutChange()
                : ProfileMessage.FailedChange({ failure })
          })
        )
    })
  )
}

/** `/profile`: the Person edits their own details. */
export const ProfilePageNoDeps = Html.component({
  name: "ProfilePage",
  props: Schema.Struct({}),
  model: Model,
  message: ProfileMessage,
  // `Me` takes no args; `undefined` would disable the query, so it gets an empty object.
  queries: { me: { query: Me, args: () => ({}) } }
}).make({
  init: () => ({
    name: null,
    attempted: false,
    submitting: false,
    signedOut: false,
    failure: null
  }),
  update: {
    UpdatedName: ($, { value }) =>
      $.evolve({ name: value }),
    SubmittedChange: ($, { accountName }) => {
      const typed = $.model.name ?? accountName

      if ($.model.submitting || typed === accountName) return $.model

      if (nameError(typed) !== null) return $.evolve({ attempted: true })

      return $.evolve({ attempted: true, submitting: true, failure: null })
        .run(ChangeProfile.make({ name: typed.trim() }))
    },
    ClickedCancel: ($) => $.run(AppNavigation.Home.push().pipe(Command.asNoop)),
    SucceededChange: ($) => $.model,
    SignedOutChange: ($) => $.evolve({ submitting: false, signedOut: true }),
    FailedChange: ($, { failure }) => $.evolve({ submitting: false, failure })
  },
  view: (h, model) => {
    if (model.signedOut) {
      return LoginPage(h, {
        key: "login",
        props: { authRequestId: "", clientId: "", email: "" }
      })
    }

    return AsyncResult.match(h.queries.me, {
      onInitial: () => h.div.children(),
      onFailure: () =>
        LoginPage(h, {
          key: "login",
          props: { authRequestId: "", clientId: "", email: "" }
        }),
      onSuccess: ({ value: account }) => {
        const typed = model.name ?? account.name
        const error = model.attempted ? nameError(typed) : null
        const unchanged = typed === account.name
        const failure = model.failure

        return SoloLayout(h, {
          brand: undefined,
          wide: true,
          children: [
            h.div.class("head").children(
              h.h1.class("h1").children("Edit profile"),
              h.p.class("sub").children("Every app shows these details the next time it signs you in.")
            ),
            // The form is the card, so the footer's Save changes submits it.
            h.form
              .attr("novalidate", "")
              .class("pcard")
              .on("submit", ProfileMessage.SubmittedChange({ accountName: account.name }))
              .children(
                h.div.class("pbody").children(
                  failure === null
                    ? null
                    : h.div.attr("role", "alert").class("alert alert-bad").children(
                      Icon(h, [
                        h.circle.attrs({ cx: "12", cy: "12", r: "10" }),
                        h.path.attr("d", "M12 8v4M12 16h.01")
                      ]),
                      h.span.children(
                        "We couldn't save your changes. Please try again in a minute.",
                        failure.reference === ""
                          ? null
                          : h.span.class("aref").children(
                            "Reference: ",
                            h.code.children(failure.reference)
                          )
                      )
                    ),
                  h.div.class("form").children(
                    h.div.class("field").children(
                      h.label.attr("for", "name").children("Name"),
                      h.input
                        .attrs({
                          id: "name",
                          type: "text",
                          placeholder: "Your name",
                          autocomplete: "name",
                          "aria-invalid": error === null ? undefined : "true"
                        })
                        .value(typed)
                        .disabled(model.submitting)
                        .on("input", ({ value }) => ProfileMessage.UpdatedName({ value })),
                      error === null ? null : h.p.class("err").children(error)
                    ),
                    h.div.class("field").children(
                      h.label.attr("for", "email").children("Email"),
                      h.input
                        .attrs({
                          id: "email",
                          type: "email",
                          autocomplete: "email"
                        })
                        .value(account.email)
                        .disabled(true),
                      h.p.class("hint").children("Your email can't be changed.")
                    )
                  )
                ),
                h.div.class("pfoot").children(
                  h.button
                    .attr("type", "button")
                    .class("btn btn-quiet")
                    .disabled(model.submitting)
                    .on("click", ProfileMessage.ClickedCancel())
                    .children("Cancel"),
                  model.submitting
                    ? h.button
                      .attr("type", "submit")
                      .class("btn btn-primary btn-busy")
                      .disabled(true)
                      .children("Saving…")
                    : h.button
                      .attr("type", "submit")
                      .class("btn btn-primary")
                      .disabled(unchanged)
                      .children("Save changes")
                )
              )
          ]
        })
      }
    })
  }
})

export const ProfilePage = ProfilePageNoDeps.pipe(Component.provide([Me.layer, ChangeProfile.layer]))
