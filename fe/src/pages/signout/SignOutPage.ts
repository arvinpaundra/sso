import { Html } from "@effect/ui/html"
import { Schema } from "effect"

const Props = Schema.Struct({ signOutRequestId: Schema.String, clientId: Schema.String })

/** `/sign-out`: the Person confirms signing out of every app, or cancels. */
export const SignOutPage = Html.component({
  name: "SignOutPage",
  props: Props,
  model: Props,
  message: Schema.Never
}).make({
  init: ($) => $.props,
  update: ($) => $.model,
  view: (h) => h.p.children("not implemented: FR2-T3")
})
