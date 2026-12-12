import type { Html } from "@effect/ui/html"
import type { Brand } from "../brands.ts"
import { SoloLayout } from "./Layouts.ts"

/** The notice after a new link is sent. It can take a minute to arrive, so the page says so. */
export const NewLinkNotice = <M>(h: Html.H<M>) =>
  h.div
    .attr("role", "status")
    .class("alert alert-info")
    .children("We sent a new link. It can take a minute to arrive.")

/**
 * The page that asks the Person to open the link. `onUseDifferentEmail` is given only when the
 * form that made the Account came before it, since only that form can take another email.
 */
export const CheckYourEmail = <M>(h: Html.H<M>, options: {
  readonly brand: Brand | undefined
  readonly email: string
  readonly noticeShown: boolean
  readonly sendable: boolean
  readonly onSend: M
  readonly onUseDifferentEmail?: M
}) =>
  SoloLayout(h, {
    brand: options.brand,
    children: [
      h.h1.class("h1").children("Check your email"),
      h.p.class("sub").children(
        "We sent a link to ",
        h.b.children(options.email),
        ". Open it within 24 hours to finish creating your account."
      ),
      options.noticeShown ? NewLinkNotice(h) : null,
      h.button
        .attr("type", "button")
        .class("btn btn-secondary")
        .disabled(!options.sendable)
        .on("click", options.onSend)
        .children("Send a new link"),
      options.onUseDifferentEmail === undefined
        ? null
        : h.button
          .attr("type", "button")
          .class("back")
          .on("click", options.onUseDifferentEmail)
          .children("Use a different email")
    ]
  })
