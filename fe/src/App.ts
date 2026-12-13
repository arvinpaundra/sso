import { Router, UiSchema } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Effect, Schema } from "effect"
import { HomePage } from "./pages/HomePage.ts"
import { ConfirmEmailPage } from "./pages/confirm-email/ConfirmEmailPage.ts"
import { ErrorPage } from "./pages/error/ErrorPage.ts"
import { GooglePage } from "./pages/google/GooglePage.ts"
import { InvalidLinkPage } from "./pages/invalid-link/InvalidLinkPage.ts"
import { LoginPage } from "./pages/login/LoginPage.ts"
import { NewPasswordPage } from "./pages/new-password/NewPasswordPage.ts"
import { ProfilePage } from "./pages/profile/ProfilePage.ts"
import { ResetPasswordPage } from "./pages/reset-password/ResetPasswordPage.ts"
import { SignUpPage } from "./pages/sign-up/SignUpPage.ts"
import { SignedOutPage } from "./pages/signout/SignedOutPage.ts"
import { SignOutPage } from "./pages/signout/SignOutPage.ts"
import { AppRoute } from "./routes.ts"

const AppProps = Schema.Struct({ route: AppRoute })

export const appProps = Effect.map(Router.currentRoute(AppRoute), (route) => ({ route }))

export const AppMessage = UiSchema.TaggedEnum({
  ChangedRoute: { route: AppRoute }
})

/** The sign-in screens: one page per route in `routes.ts`. */
export const App = Html.component({
  name: "App",
  props: AppProps,
  model: Schema.Struct({ route: AppRoute }),
  message: AppMessage
}).make({
  init: ($) => ({ route: $.props.route }),
  update: {
    ChangedRoute: (_, { route }) => ({ route })
  },
  subscriptions: ({ model }) => [
    Router.subscription(AppRoute, model.route, (route) => AppMessage.ChangedRoute({ route }))
  ],
  view: (h, { route }) =>
    h.div.children(
      AppRoute.match(route, {
        Home: () => HomePage(h, { key: "home" }),
        Profile: () => ProfilePage(h, { key: "profile" }),
        Login: (route) =>
          LoginPage(h, {
            key: "login",
            props: {
              authRequestId: route.search.auth_request_id,
              clientId: route.search.client_id,
              email: route.search.email
            }
          }),
        Google: (route) =>
          GooglePage(h, {
            key: "google",
            props: {
              authRequestId: route.search.auth_request_id,
              clientId: route.search.client_id
            }
          }),
        SignUp: (route) =>
          SignUpPage(h, {
            key: "sign-up",
            props: {
              authRequestId: route.search.auth_request_id,
              clientId: route.search.client_id,
              email: route.search.email
            }
          }),
        ConfirmEmail: () => ConfirmEmailPage(h, { key: "confirm-email" }),
        ResetPassword: (route) =>
          ResetPasswordPage(h, {
            key: "reset-password",
            props: {
              authRequestId: route.search.auth_request_id,
              clientId: route.search.client_id,
              email: route.search.email
            }
          }),
        NewPassword: (route) =>
          NewPasswordPage(h, {
            key: "new-password",
            props: {
              authRequestId: route.search.auth_request_id,
              clientId: route.search.client_id
            }
          }),
        InvalidLink: (route) =>
          InvalidLinkPage(h, {
            key: "invalid-link",
            props: { reference: route.search.reference }
          }),
        SignOut: (route) =>
          SignOutPage(h, {
            key: "sign-out",
            props: {
              signOutRequestId: route.search.sign_out_request_id,
              clientId: route.search.client_id
            }
          }),
        SignedOut: (route) =>
          SignedOutPage(h, {
            key: "signed-out",
            props: { clientId: route.search.client_id }
          }),
        Error: (route) =>
          ErrorPage(h, {
            key: "error",
            props: {
              reference: route.search.reference,
              authRequestId: route.search.auth_request_id,
              clientId: route.search.client_id
            }
          }),
        NotFound: () => InvalidLinkPage(h, { key: "not-found", props: { reference: "" } })
      })
    )
})
