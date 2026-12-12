import { Html } from "@effect/ui/html"
import { Schema } from "effect"
import { SoloLayout } from "../../components/Layouts.ts"

/** `/confirm-email#<token>`: opens a Confirmation Link, or shows that it has expired. */
export const ConfirmEmailPage = Html.component({
  name: "ConfirmEmailPage",
  props: Schema.Struct({}),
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
