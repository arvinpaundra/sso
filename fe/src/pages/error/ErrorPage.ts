import { Command, Component, UiSchema } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Schema } from "effect"
import { brandFor } from "../../brands.ts"
import { Reference, SoloLayout } from "../../components/Layouts.ts"
import { AppNavigation } from "../../navigation/AppNavigation.ts"

export const ErrorMessage = UiSchema.TaggedEnum({ ClickedTryAgain: {} })

/** `/error`: the sign-in failed for a reason the person can't fix on the page. */
export const ErrorPage = Html.component({
  name: "ErrorPage",
  props: Schema.Struct({
    reference: Schema.String,
    clientId: Schema.String
  }),
  model: Schema.Struct({
    reference: Schema.String,
    clientId: Schema.String
  }),
  message: ErrorMessage
}).make({
  init: ($) => ({
    reference: $.props.reference,
    clientId: $.props.clientId
  }),
  update: {
    ClickedTryAgain: ($) =>
      $.run(AppNavigation.Login.push({ search: { client_id: $.model.clientId } }).pipe(Command.asNoop))
  },
  view: (h, model) =>
    SoloLayout(h, {
      brand: brandFor(model.clientId),
      children: [
        h.h1.class("h1").children("Something went wrong"),
        h.p.class("sub").children("We couldn't finish signing you in. Please try again in a minute."),
        h.button
          .attr("type", "button")
          .class("btn btn-primary")
          .on("click", ErrorMessage.ClickedTryAgain())
          .children("Try again"),
        Reference(h, model.reference)
      ]
    })
})
