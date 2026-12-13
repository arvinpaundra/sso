import { Route } from "@effect/ui"
import { Effect, Schema } from "effect"

/** A query param that is "" when absent. */
const param = Schema.String.pipe(Schema.withDecodingDefaultKey(Effect.succeed("")))

/**
 * Go sends the Person to `/login?auth_request_id=<id>&client_id=<client_id>`,
 * to `/google?…` after a Google sign-in that didn't finish,
 * to `/invalid-link?reference=<code>` for an unknown app or return address,
 * to `/sign-out?sign_out_request_id=<id>&client_id=<client_id>` for a sign-out to confirm,
 * and to `/signed-out?client_id=<client_id>` once signed out.
 * An app may link to `/profile`, so that address must not change.
 * Confirmation emails link to `/confirm-email#<token>`, and reset emails to
 * `/new-password?auth_request_id=<id>&client_id=<client_id>#<token>`.
 */
export const AppRoute = Route.union({
  Home: Route.make("/"),
  Profile: Route.make("/profile"),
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
  SignUp: Route.make("/sign-up", {
    search: {
      auth_request_id: param,
      client_id: param,
      email: param
    }
  }),
  ConfirmEmail: Route.make("/confirm-email"),
  ResetPassword: Route.make("/reset-password", {
    search: {
      auth_request_id: param,
      client_id: param,
      email: param
    }
  }),
  NewPassword: Route.make("/new-password", {
    search: {
      auth_request_id: param,
      client_id: param
    }
  }),
  InvalidLink: Route.make("/invalid-link", { search: { reference: param } }),
  SignOut: Route.make("/sign-out", {
    search: {
      sign_out_request_id: param,
      client_id: param
    }
  }),
  SignedOut: Route.make("/signed-out", { search: { client_id: param } }),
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
