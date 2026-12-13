import type { Account } from "@sso/contract"
import type { Html } from "@effect/ui/html"
import { initials } from "./AccountCard.ts"
import { Icon } from "./Layouts.ts"

/**
 * The signed-in account in one row, with Edit profile and Sign out as icon buttons. While signing
 * out, the Sign out button shows a spinner and both buttons are inactive.
 */
export const ProfileCard = <M>(h: Html.H<M>, options: {
  readonly account: Account
  readonly signingOut: boolean
  readonly onEdit: M
  readonly onSignOut: M
}) =>
  h.div.class("pcard").children(
    h.div.class("pid").children(
      options.account.pictureUrl === null
        ? h.div.class("avatar avatar-lg").children(initials(options.account.name))
        : h.img.class("avatar avatar-lg").attrs({ src: options.account.pictureUrl, alt: "" }),
      h.div.class("pwho").children(
        h.div.class("pname").children(options.account.name),
        h.div.class("pmail").children(options.account.email)
      ),
      h.div.class("pacts").children(
        h.button
          .attr("type", "button")
          .class("ibtn")
          .attrs({ "aria-label": "Edit profile" })
          .disabled(options.signingOut)
          .on("click", options.onEdit)
          .children(
            Icon(h, [
              h.path.attr("d", "M12 20h9M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z")
            ])
          ),
        options.signingOut
          ? h.button
            .attr("type", "button")
            .class("ibtn")
            .attrs({ "aria-label": "Signing out…" })
            .disabled(true)
            .children(h.span.class("spin"))
          : h.button
            .attr("type", "button")
            .class("ibtn")
            .attrs({ "aria-label": "Sign out" })
            .on("click", options.onSignOut)
            .children(
              Icon(h, [
                h.path.attr("d", "M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9")
              ])
            )
      )
    )
  )
