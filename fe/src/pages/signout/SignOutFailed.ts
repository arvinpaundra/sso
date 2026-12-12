import type { Html } from "@effect/ui/html"
import type { Brand } from "../../brands.ts"
import { Reference, SoloLayout } from "../../components/Layouts.ts"

/** "Something went wrong" when a sign-out fails for a reason the Person can't fix here. */
export const SignOutFailed = <M>(h: Html.H<M>, options: {
  readonly brand: Brand | undefined
  readonly reference: string
}) =>
  SoloLayout(h, {
    brand: options.brand,
    children: [
      h.h1.class("h1").children("Something went wrong"),
      h.p.class("sub").children("We couldn't finish signing you out. Please try again in a minute."),
      Reference(h, options.reference)
    ]
  })
