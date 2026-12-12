import {
  type Account,
  type LinkExpired,
  type LinkSent,
  type SendLinkRequest,
  type SignUpRequest,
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
import { Context, Effect, Layer, Schema } from "effect"
import { HttpClientError } from "effect/http"
import { HttpApiClient } from "effect/http-api"

/** Keeps the errors the contract names, for the pages to show; a broken connection or answer is a defect. */
const dieUnlessNamed = <A, E, R>(
  call: Effect.Effect<A, E | HttpClientError.HttpClientError | Schema.SchemaError, R>
): Effect.Effect<A, E, R> =>
  Effect.catch(call, (error) =>
    HttpClientError.isHttpClientError(error) || Schema.isSchemaError(error)
      ? Effect.die(error)
      : Effect.fail(error))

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
  signUp(request: SignUpRequest): Effect.Effect<LinkSent, Unexpected>
  confirmEmail(token: string): Effect.Effect<SignedIn, LinkExpired | Unexpected>
  sendLink(request: SendLinkRequest): Effect.Effect<LinkSent, Unexpected>
}>()("sso/SsoClient") {
  static readonly layerHttp = Layer.effect(
    SsoClient,
    Effect.gen(function*() {
      const client = yield* HttpApiClient.make(SsoApi)

      return SsoClient.of({
        signIn: (payload) => client.signIn.signIn({ payload }).pipe(dieUnlessNamed),
        me: client.signIn.me().pipe(dieUnlessNamed),
        // A sign-in opened directly has no Auth Request; Go then reads the outcome from its cookie.
        googleOutcome: (authRequestID) =>
          client.signIn.googleOutcome({ query: authRequestID === "" ? {} : { auth_request_id: authRequestID } })
            .pipe(dieUnlessNamed),
        signOut: (payload) => client.signOut.signOut({ payload }).pipe(dieUnlessNamed),
        signUp: (payload) => client.signUp.signUp({ payload }).pipe(dieUnlessNamed),
        confirmEmail: (token) => client.signUp.confirmEmail({ payload: { token } }).pipe(dieUnlessNamed),
        sendLink: (payload) => client.signUp.sendLink({ payload }).pipe(dieUnlessNamed)
      })
    })
  )
}
