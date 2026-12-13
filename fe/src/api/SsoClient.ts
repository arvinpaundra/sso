import {
  type Account,
  type AccountExists,
  type LinkExpired,
  type LinkSent,
  type SendLinkRequest,
  type SignUpRequest,
  type AuthRequestExpired,
  type EmailNotConfirmed,
  type GoogleOutcome,
  type InvalidCredentials,
  type CheckResetLinkRequest,
  type NotFound,
  type NotSignedIn,
  type ProfileChange,
  type ResetLink,
  type ResetLinkExpired,
  type ResetPasswordRequest,
  type SendResetLinkRequest,
  type SignedIn,
  type SignedOut,
  type SignInRequest,
  type SignOutRequest,
  type SignOutRequestExpired,
  SsoApi,
  type TooManyAttempts,
  Unexpected
} from "@sso/contract"
import { Context, Effect, Layer, Schema } from "effect"
import { HttpClientError } from "effect/http"
import { HttpApiClient } from "effect/http-api"

/**
 * Keeps the errors the contract names, for the pages to show. A broken connection or answer becomes
 * `Unexpected` without a Reference code: as a defect it would leave the page blank.
 */
const unexpectedUnlessNamed = <A, E, R>(
  call: Effect.Effect<A, E | HttpClientError.HttpClientError | Schema.SchemaError, R>
): Effect.Effect<A, E | Unexpected, R> =>
  Effect.mapError(call, (error) =>
    HttpClientError.isHttpClientError(error) || Schema.isSchemaError(error)
      ? new Unexpected({ message: error.message, reference: "" })
      : error)

/** The app's only way to call Go. Tests provide a fake with `Layer.succeed(SsoClient)(…)`. */
export class SsoClient extends Context.Service<SsoClient, {
  signIn(
    request: SignInRequest
  ): Effect.Effect<SignedIn, InvalidCredentials | TooManyAttempts | EmailNotConfirmed | AuthRequestExpired | Unexpected>
  readonly me: Effect.Effect<Account, NotSignedIn | Unexpected>
  googleOutcome(authRequestID: string): Effect.Effect<GoogleOutcome, NotFound | Unexpected>
  signOut(request: SignOutRequest): Effect.Effect<SignedOut, SignOutRequestExpired | Unexpected>
  signUp(request: SignUpRequest): Effect.Effect<LinkSent, AccountExists | Unexpected>
  confirmEmail(token: string): Effect.Effect<SignedIn, LinkExpired | Unexpected>
  sendLink(request: SendLinkRequest): Effect.Effect<LinkSent, Unexpected>
  sendResetLink(request: SendResetLinkRequest): Effect.Effect<LinkSent, Unexpected>
  checkResetLink(request: CheckResetLinkRequest): Effect.Effect<ResetLink, ResetLinkExpired | Unexpected>
  resetPassword(request: ResetPasswordRequest): Effect.Effect<SignedIn, ResetLinkExpired | Unexpected>
  changeProfile(request: ProfileChange): Effect.Effect<Account, NotSignedIn | Unexpected>
}>()("sso/SsoClient") {
  static readonly layerHttp = Layer.effect(
    SsoClient,
    Effect.gen(function*() {
      const client = yield* HttpApiClient.make(SsoApi)

      return SsoClient.of({
        signIn: (payload) => client.signIn.signIn({ payload }).pipe(unexpectedUnlessNamed),
        me: client.signIn.me().pipe(unexpectedUnlessNamed),
        // A sign-in opened directly has no Auth Request; Go then reads the outcome from its cookie.
        googleOutcome: (authRequestID) =>
          client.signIn.googleOutcome({ query: authRequestID === "" ? {} : { auth_request_id: authRequestID } })
            .pipe(unexpectedUnlessNamed),
        signOut: (payload) => client.signOut.signOut({ payload }).pipe(unexpectedUnlessNamed),
        signUp: (payload) => client.signUp.signUp({ payload }).pipe(unexpectedUnlessNamed),
        confirmEmail: (token) => client.signUp.confirmEmail({ payload: { token } }).pipe(unexpectedUnlessNamed),
        sendLink: (payload) => client.signUp.sendLink({ payload }).pipe(unexpectedUnlessNamed),
        sendResetLink: (payload) => client.resetPassword.sendResetLink({ payload }).pipe(unexpectedUnlessNamed),
        checkResetLink: (payload) => client.resetPassword.checkResetLink({ payload }).pipe(unexpectedUnlessNamed),
        resetPassword: (payload) => client.resetPassword.resetPassword({ payload }).pipe(unexpectedUnlessNamed),
        changeProfile: (payload) => client.profile.changeProfile({ payload }).pipe(unexpectedUnlessNamed)
      })
    })
  )
}
