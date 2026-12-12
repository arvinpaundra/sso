import { Account, NotSignedIn, Unexpected } from "@sso/contract"
import { Query } from "@effect/ui"
import { Effect, Schema } from "effect"
import { SsoClient } from "../api/SsoClient.ts"

/** The Account behind the browser's session, or why there is none. */
export class Me extends Query.Service<Me>()("sso/Me", {
  success: Account,
  error: Schema.Union([NotSignedIn, Unexpected]),
  staleTime: "30 seconds"
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      return () => sso.me
    })
  )
}
