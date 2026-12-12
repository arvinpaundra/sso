import { AuthRequestID, GoogleOutcome, NotFound, Unexpected } from "@sso/contract"
import { Query } from "@effect/ui"
import { Effect, Schema } from "effect"
import { SsoClient } from "../api/SsoClient.ts"

/** What the Google sign-in of an Auth Request ended with. */
export class GoogleOutcomeQuery extends Query.Service<GoogleOutcomeQuery>()("sso/GoogleOutcome", {
  args: { authRequestId: AuthRequestID },
  success: GoogleOutcome,
  error: Schema.Union([NotFound, Unexpected]),
  staleTime: "30 seconds"
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      return ({ authRequestId }) => sso.googleOutcome(authRequestId)
    })
  )
}
