import { OpenApi } from "effect/http-api"
import { SsoApi } from "../src/api.ts"

await Bun.write(new URL("../openapi.json", import.meta.url), JSON.stringify(OpenApi.fromApi(SsoApi), null, 2) + "\n")
