import type { View } from "@effect/ui"
import type { Html } from "@effect/ui/html"
import type { Brand } from "../brands.ts"

/** The Client's logo, with its name as the alt text. */
export const Logo = <M>(h: Html.H<M>, brand: Brand) =>
  h.img.attrs({
    src: brand.logoUrl,
    alt: brand.name,
    height: "32"
  })

/** Google's four-colour "G", drawn beside "Continue with Google". Decorative, so it is hidden from assistive tech. */
export const GoogleMark = <M>(h: Html.H<M>) =>
  h.svg
    .attrs({
      width: "18",
      height: "18",
      viewBox: "0 0 24 24",
      "aria-hidden": "true"
    })
    .children(
      h.path.attr("fill", "#4285F4").attr(
        "d",
        "M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z"
      ),
      h.path.attr("fill", "#34A853").attr(
        "d",
        "M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.290-1.93-6.16-4.53H2.18v2.84A11 11 0 0 0 12 23z"
      ),
      h.path.attr("fill", "#FBBC05").attr(
        "d",
        "M5.84 14.09A6.6 6.6 0 0 1 5.5 12c0-.73.13-1.43.34-2.09V7.07H2.18A11 11 0 0 0 1 12c0 1.77.43 3.45 1.18 4.93z"
      ),
      h.path.attr("fill", "#EA4335").attr(
        "d",
        "M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15A11 11 0 0 0 2.18 7.07l3.66 2.84C6.71 7.31 9.14 5.38 12 5.38z"
      )
    )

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

/**
 * A single icon, drawn with strokes in the current colour. Decorative, so it is hidden from
 * assistive tech; the button or notice it sits in carries the words.
 */
export const Icon = <M, C extends View.Children<M>>(h: Html.H<M>, shapes: C) =>
  h.svg
    .class("i")
    .attrs({
      viewBox: "0 0 24 24",
      "aria-hidden": "true"
    })
    .children(shapes)

/**
 * A single column with the Client's logo above the heading, or none with no Client. The `wide`
 * column is for the profile card and its form.
 */
export const SoloLayout = <M, C extends View.Children<M>>(h: Html.H<M>, options: {
  readonly brand: Brand | undefined
  readonly wide?: boolean
  readonly children: C
}) =>
  h.div.class("solo").children(
    h.div.class("auth-form").children(
      h.div.class(options.wide === true ? "auth-card wide" : "auth-card").children(
        options.brand === undefined ? null : h.div.class("auth-logo").children(Logo(h, options.brand)),
        options.children
      )
    )
  )

/** "Reference: <code>", or nothing when there is no reference. */
export const Reference = <M>(h: Html.H<M>, reference: string) =>
  reference === "" ? null : h.p.class("ref").children("Reference: ", h.code.children(reference))
