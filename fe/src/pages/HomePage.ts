import { Component } from "@effect/ui"
import { Html } from "@effect/ui/html"
import { Schema } from "effect"
import { AsyncResult } from "effect/reactivity"
import { SoloLayout } from "../components/Layouts.ts"
import { Me } from "../queries/Me.ts"
import { LoginPage } from "./login/LoginPage.ts"

/** The initials of a name, for the avatar when there is no picture. */
const initials = (name: string): string =>
  name
    .split(/\s+/)
    .filter((part) => part !== "")
    .slice(0, 2)
    .map((part) => part[0]!.toUpperCase())
    .join("")

/**
 * `/`: "You're signed in" when the browser has a session, otherwise the sign-in page with
 * no Client.
 */
export const HomePageNoDeps = Html.component({
  name: "HomePage",
  model: Schema.Struct({}),
  message: Schema.Never,
  // `Me` takes no args; `undefined` would disable the query, so it gets an empty object.
  queries: { me: { query: Me, args: () => ({}) } }
}).make({
  init: () => ({}),
  update: ($) => $.model,
  view: (h) =>
    AsyncResult.match(h.queries.me, {
      onInitial: () => h.div.children(),
      onFailure: () =>
        LoginPage(h, {
          key: "login",
          props: { authRequestId: "", clientId: "", email: "" }
        }),
      onSuccess: ({ value: account }) =>
        SoloLayout(h, {
          brand: undefined,
          children: [
            h.h1.class("h1").children("You're signed in"),
            h.p.class("sub").children("Every app signs you in with this account automatically."),
            h.div.class("acct").children(
              account.pictureUrl === null
                ? h.div.class("avatar").children(initials(account.name))
                : h.img.class("avatar").attrs({ src: account.pictureUrl, alt: "" }),
              h.div.children(
                h.div.class("name").children(account.name),
                h.div.class("email").children(account.email)
              )
            ),
            h.button.attr("type", "button").class("btn btn-secondary").disabled(true).children("Sign out")
          ]
        })
    })
})

export const HomePage = HomePageNoDeps.pipe(Component.provide([Me.layer]))
