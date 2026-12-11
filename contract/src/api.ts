import { HttpApi, OpenApi } from "effect/http-api"
import { SignInGroup } from "./signIn.ts"

/**
 * Our own JSON API (ADR 24). Go implements it; the app calls it through `HttpApiClient.make(SsoApi)`.
 * OpenID Connect endpoints follow the specification and are not here.
 */
export class SsoApi extends HttpApi.make("sso")
  .add(SignInGroup)
  .prefix("/api")
  .annotateMerge(OpenApi.annotations({ title: "SSO API" }))
{}
