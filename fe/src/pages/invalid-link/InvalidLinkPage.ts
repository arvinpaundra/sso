import { Html } from "@effect/ui/html"
import { Schema } from "effect"
import { Reference, SoloLayout } from "../../components/Layouts.ts"

/** `/invalid-link`: the app that sent the person here isn't set up correctly. */
export const InvalidLinkPage = Html.component({
  name: "InvalidLinkPage",
  props: Schema.Struct({ reference: Schema.String }),
  model: Schema.Struct({ reference: Schema.String }),
  message: Schema.Never
}).make({
  init: ($) => ({ reference: $.props.reference }),
  update: ($) => $.model,
  view: (h, model) =>
    SoloLayout(h, {
      brand: undefined,
      children: [
        h.h1.class("h1").children("This sign-in link isn't valid"),
        h.p.class("sub").children(
          "The app that sent you here isn't set up correctly. Go back to it and try again. If this keeps happening, contact that app's support."
        ),
        Reference(h, model.reference)
      ]
    })
})
