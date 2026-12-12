import { type SignOutRequest, Unexpected } from "@sso/contract"
import { Command, UiSchema } from "@effect/ui"
import { Effect, Schema } from "effect"
import { SsoClient } from "../../api/SsoClient.ts"
import { Navigation } from "../../navigation/Navigation.ts"

export const SignOutResult = UiSchema.TaggedEnum({
  SucceededSignOut: {},
  ExpiredSignOut: {},
  FailedSignOut: { failure: Unexpected }
})

/**
 * Sends the sign-out to Go, then moves the browser where Go says. An empty
 * `signOutRequestId` signs out without a confirmation, so the key is left out.
 */
export class SignOut extends Command.Service<SignOut>()("signout/SignOut", {
  args: { signOutRequestId: Schema.String },
  success: SignOutResult
}) {
  static readonly layer = this.toLayer(
    Effect.gen(function*() {
      const sso = yield* SsoClient
      const navigation = yield* Navigation
      return ({ signOutRequestId }) => {
        const request: SignOutRequest = signOutRequestId === "" ? {} : { signOutRequestId }

        return sso.signOut(request).pipe(
          Effect.flatMap(({ redirect }) => navigation.assign(redirect)),
          Effect.match({
            onSuccess: () => SignOutResult.SucceededSignOut(),
            onFailure: (failure) =>
              failure._tag === "SignOutRequestExpired"
                ? SignOutResult.ExpiredSignOut()
                : SignOutResult.FailedSignOut({ failure })
          })
        )
      }
    })
  )
}
