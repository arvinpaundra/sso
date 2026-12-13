import type { Account } from "@sso/contract"
import type { Html } from "@effect/ui/html"

/** The initials of a name, for the avatar when there is no picture. */
export const initials = (name: string): string =>
  name
    .split(/\s+/)
    .filter((part) => part !== "")
    .slice(0, 2)
    .map((part) => part[0]!.toUpperCase())
    .join("")

/** The Person's picture or initials, name and email. */
export const AccountCard = <M>(h: Html.H<M>, account: Account) =>
  h.div.class("acct").children(
    account.pictureUrl === null
      ? h.div.class("avatar").children(initials(account.name))
      : h.img.class("avatar").attrs({ src: account.pictureUrl, alt: "" }),
    h.div.children(
      h.div.class("name").children(account.name),
      h.div.class("email").children(account.email)
    )
  )
