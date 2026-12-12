import { Router } from "@effect/ui"
import { AppRoute } from "../routes.ts"

/** Moves between the app's own pages with `push` and `replace`, as Commands. */
export const AppNavigation = Router.navigable(AppRoute)

/**
 * A path with its non-empty query params, in the order given. Links to the pages that
 * come later carry the same params as the sign-in page they came from.
 */
export const withQuery = (path: string, params: Readonly<Record<string, string>>): string => {
  const search = new URLSearchParams(Object.entries(params).filter(([, value]) => value !== ""))
  const text = search.toString()
  return text === "" ? path : `${path}?${text}`
}
