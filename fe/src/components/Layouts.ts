import type { View } from "@effect/ui"
import type { Html } from "@effect/ui/html"
import type { Brand } from "../brands.ts"

/** The Client's logo, with its name as the alt text. */
export const Logo = <M>(h: Html.H<M>, brand: Brand) =>
  h.img.attrs({
    src: brand.logoUrl,
    alt: brand.name,
    width: "75",
    height: "32"
  })

/**
 * The page with the dark art panel on the left and the form on the right. The panel is
 * hidden on a phone, and the Client's logo moves into the form.
 */
export const SplitLayout = <M, C extends View.Children<M>>(h: Html.H<M>, options: {
  readonly brand: Brand | undefined
  readonly children: C
}) =>
  h.div.class("auth").children(
    h.div.class("auth-art").children(
      h.div.class("art-top").children(
        options.brand === undefined ? null : Logo(h, options.brand),
        options.brand === undefined ? null : h.span.class("art-name").children(options.brand.name)
      ),
      h.div.class("art-copy").children(
        h.span.class("eyebrow").children("Single sign-on"),
        h.h2.children("One account for every app."),
        h.p.class("lede").children("Sign in once, and every app knows it's you.")
      ),
      h.span.class("fine").children("Apps never see your password.")
    ),
    h.div.class("auth-form").children(
      h.div.class("auth-card").children(
        options.brand === undefined ? null : h.div.class("auth-logo").children(Logo(h, options.brand)),
        options.children
      )
    )
  )

/** A single column with the Client's logo above the heading, or none with no Client. */
export const SoloLayout = <M, C extends View.Children<M>>(h: Html.H<M>, options: {
  readonly brand: Brand | undefined
  readonly children: C
}) =>
  h.div.class("solo").children(
    h.div.class("auth-form").children(
      h.div.class("auth-card").children(
        options.brand === undefined ? null : h.div.class("auth-logo").children(Logo(h, options.brand)),
        options.children
      )
    )
  )

/** "Reference: <code>", or nothing when there is no reference. */
export const Reference = <M>(h: Html.H<M>, reference: string) =>
  reference === "" ? null : h.p.class("ref").children("Reference: ", h.code.children(reference))
