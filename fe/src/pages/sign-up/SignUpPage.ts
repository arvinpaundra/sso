import { Html } from "@effect/ui/html"
import { Schema } from "effect"
import { SoloLayout } from "../../components/Layouts.ts"

/** `/sign-up`: Create your account, then Check your email. */
export const SignUpPage = Html.component({
  name: "SignUpPage",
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
  view: (h) =>
    SoloLayout(h, {
      brand: undefined,
      children: [h.p.children("not implemented: FR3-T3")]
    })
})
