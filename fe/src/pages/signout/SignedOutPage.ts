import { Command, UiSchema } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Schema } from "effect"
import { brandFor } from "../../brands.ts"
import { SoloLayout } from "../../components/Layouts.ts"
import { AppNavigation } from "../../navigation/AppNavigation.ts"

const Props = Schema.Struct({ clientId: Schema.String })

export const SignedOutMessage = UiSchema.TaggedEnum({ ClickedSignInAgain: {} })

/** `/signed-out`: the Person is signed out of every app in this browser. */
export const SignedOutPage = Html.component({
  name: "SignedOutPage",
  props: Props,
  model: Props,
  message: SignedOutMessage
}).make({
  init: ($) => $.props,
  update: {
    ClickedSignInAgain: ($) => $.run(AppNavigation.Home.push().pipe(Command.asNoop))
  },
  view: (h, model) =>
    SoloLayout(h, {
      brand: brandFor(model.clientId),
      children: [
        h.h1.class("h1").children("You're signed out"),
        h.p.class("sub").children("You've been signed out of every app in this browser."),
        h.button
          .attr("type", "button")
          .class("btn btn-secondary")
          .on("click", SignedOutMessage.ClickedSignInAgain())
          .children("Sign in again")
      ]
    })
})
