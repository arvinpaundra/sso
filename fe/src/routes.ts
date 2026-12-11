import { Route } from "@effect/ui"
import { Effect, Schema } from "effect"

/** A query param that is "" when absent. */
const param = Schema.String.pipe(Schema.withDecodingDefaultKey(Effect.succeed("")))

/**
 * Go sends the Person to `/login?auth_request_id=<id>&client_id=<client_id>` (ADR 28),
 * to `/google?…` after a Google sign-in that didn't finish (ADR 29),
 * and to `/invalid-link?reference=<code>` for an unknown app or return address (ADR 18).
 */
export const AppRoute = Route.union({
  Home: Route.make("/"),
  Login: Route.make("/login", {
    search: {
      auth_request_id: param,
      client_id: param,
      email: param
    }
  }),
  Google: Route.make("/google", {
    search: {
      auth_request_id: param,
      client_id: param
    }
  }),
  InvalidLink: Route.make("/invalid-link", { search: { reference: param } }),
  Error: Route.make("/error", {
    search: {
      reference: param,
      auth_request_id: param,
      client_id: param
    }
  }),
  NotFound: Route.make("/*")
})
export type AppRoute = typeof AppRoute.Type
