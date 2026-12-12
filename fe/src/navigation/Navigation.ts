import { Context, Effect, Layer } from "effect"

/**
 * Full-page navigation out of the app: the provider's callback after sign-in, and `/login/google`.
 * The Router only moves between the app's own routes. Tests provide a fake that records the URL.
 */
export class Navigation extends Context.Service<Navigation, {
  assign(url: string): Effect.Effect<void>
  /**
   * The address's fragment without the `#`, "" when there is none. The fragment is removed from the
   * address, so a Confirmation Link's token doesn't stay in the history.
   */
  readonly takeFragment: Effect.Effect<string>
}>()("sso/Navigation") {
  static readonly layerBrowser = Layer.succeed(Navigation)(
    Navigation.of({
      assign: (url) => Effect.sync(() => window.location.assign(url)),
      takeFragment: Effect.sync(() => {
        const fragment = window.location.hash.slice(1)
        if (fragment !== "") window.history.replaceState(null, "", window.location.pathname + window.location.search)
        return fragment
      })
    })
  )
}
