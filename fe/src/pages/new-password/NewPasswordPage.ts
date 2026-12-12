import { Html } from "@effect/ui/html"
import { Schema } from "effect"

/** `/new-password#<token>`: opens a Reset Link and takes the new password. */
export const NewPasswordPage = Html.component({
  name: "NewPasswordPage",
  props: Schema.Struct({
    authRequestId: Schema.String,
    clientId: Schema.String
  }),
  model: Schema.Struct({}),
  message: Schema.Never
}).make({
  init: () => ({}),
  update: ($) => $.model,
  view: (h) => h.p.children("not implemented: FR4-T3")
})
