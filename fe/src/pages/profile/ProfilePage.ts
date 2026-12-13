import { Html } from "@effect/ui/html"
import { Schema } from "effect"

/** `/profile`: the Person edits their own details. */
export const ProfilePage = Html.component({
  name: "ProfilePage",
  props: Schema.Struct({}),
  model: Schema.Struct({}),
  message: Schema.Never
}).make({
  init: () => ({}),
  update: ($) => $.model,
  view: (h) => h.p.children("not implemented: FR5-T2")
})
