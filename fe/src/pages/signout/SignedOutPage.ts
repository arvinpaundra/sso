import { Html } from "@effect/ui/html"
import { Schema } from "effect"

const Props = Schema.Struct({ clientId: Schema.String })

/** `/signed-out`: the Person is signed out of every app in this browser. */
export const SignedOutPage = Html.component({
  name: "SignedOutPage",
  props: Props,
  model: Props,
  message: Schema.Never
}).make({
  init: ($) => $.props,
  update: ($) => $.model,
  view: (h) => h.p.children("not implemented: FR2-T3")
})
