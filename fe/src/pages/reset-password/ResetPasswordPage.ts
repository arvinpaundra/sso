import { Html } from "@effect/ui/html"
import { Schema } from "effect"

/** `/reset-password`: asks for the email a Reset Link goes to. */
export const ResetPasswordPage = Html.component({
  name: "ResetPasswordPage",
  props: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String,
    email: Schema.String
  }),
  model: Schema.Struct({}),
  message: Schema.Never
}).make({
  init: () => ({}),
  update: ($) => $.model,
  view: (h) => h.p.children("not implemented: FR4-T3")
})
