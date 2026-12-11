import { Router, UiSchema } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Effect, Schema } from "effect"
import { AppRoute } from "./routes.ts"

const AppProps = Schema.Struct({ route: AppRoute })

export const appProps = Effect.map(Router.currentRoute(AppRoute), (route) => ({ route }))

/** The sign-in screens: one page per route in `routes.ts`. */
export const App = Html.component({
  name: "App",
  props: AppProps,
  model: Schema.Struct({}),
  message: UiSchema.TaggedEnum({ NotImplemented: {} })
}).make({
  init: () => ({}),
  update: { NotImplemented: ($) => $.model },
  view: (h) => h.p.children("not implemented: FR1-T6")
})
