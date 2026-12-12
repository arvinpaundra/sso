import {
  type Account,
  type AuthRequestExpired,
  type EmailNotConfirmed,
  type GoogleOutcome,
  type InvalidCredentials,
  type NotFound,
  type NotSignedIn,
  type SignedIn,
  type SignedOut,
  type SignInRequest,
  type SignOutRequest,
  type SignOutRequestExpired,
  SsoApi,
  type TooManyAttempts,
  type Unexpected
} from "@sso/contract"
import { Context, Effect, Layer } from "effect"
import { HttpApiClient } from "effect/http-api"

/**
 * The app's only way to call Go. Tests provide a fake with `Layer.succeed(SsoClient)(…)`.
 * A failure the contract doesn't name (network, a 400) arrives as a defect.
 */
export class SsoClient extends Context.Service<SsoClient, {
  signIn(
    request: SignInRequest
  ): Effect.Effect<SignedIn, InvalidCredentials | TooManyAttempts | EmailNotConfirmed | AuthRequestExpired | Unexpected>
  readonly me: Effect.Effect<Account, NotSignedIn | Unexpected>
  googleOutcome(authRequestID: string): Effect.Effect<GoogleOutcome, NotFound | Unexpected>
  signOut(request: SignOutRequest): Effect.Effect<SignedOut, SignOutRequestExpired | Unexpected>
}>()("sso/SsoClient") {
  static readonly layerHttp = Layer.effect(
    SsoClient,
    Effect.gen(function*() {
      const client = yield* HttpApiClient.make(SsoApi)

      return SsoClient.of({
        signIn: (payload) => client.signIn.signIn({ payload }).pipe(Effect.orDie),
        me: client.signIn.me().pipe(Effect.orDie),
        // A sign-in opened directly has no Auth Request; Go then reads the outcome from its cookie.
        googleOutcome: (authRequestID) =>
          client.signIn.googleOutcome({ query: authRequestID === "" ? {} : { auth_request_id: authRequestID } })
            .pipe(Effect.orDie),
        signOut: (payload) => client.signOut.signOut({ payload }).pipe(Effect.orDie)
      })
    })
  )
}
