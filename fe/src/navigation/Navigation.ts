import { Context, Effect, Layer } from "effect"

/**
 * Full-page navigation out of the app: the provider's callback after sign-in, and `/login/google`.
 * The Router only moves between the app's own routes. Tests provide a fake that records the URL.
 */
export class Navigation extends Context.Service<Navigation, {
  assign(url: string): Effect.Effect<void>
}>()("sso/Navigation") {
  static readonly layerBrowser = Layer.succeed(Navigation)(
    Navigation.of({ assign: (url) => Effect.sync(() => window.location.assign(url)) })
  )
}
