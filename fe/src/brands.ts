/**
 * The apps whose brand the pages show, keyed by `client_id` (ADR 28).
 * Cosmetic only: the Auth Request decides where the Person returns.
 * Kept in step by hand with the `clients` rows, which emails use (FR-3);
 * `logoUrl` is the app's own https logo, the same as its `clients.logo_url` (ADR 17).
 */
export interface Brand {
  readonly name: string
  readonly logoUrl: string
}

const brands: ReadonlyMap<string, Brand> = new Map([
  ["voca", { name: "Voca", logoUrl: "https://voca.arvinpaundra.xyz/icon.svg" }]
])

/** `undefined` for a missing or unknown `client_id`: the page shows no brand. */
export const brandFor = (clientId: string): Brand | undefined => brands.get(clientId)
