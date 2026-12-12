import "./styles.css"
import { BrowserHost, BrowserRouter } from "@effect/ui/html"
import { Effect, Layer } from "effect"
import { FetchHttpClient } from "effect/http"
import { SsoClient } from "./api/SsoClient.ts"
import { App, appProps } from "./App.ts"
import { Navigation } from "./navigation/Navigation.ts"
import { AppRoute } from "./routes.ts"

const Main = BrowserHost.mount(App, appProps, document.getElementById("root")!).pipe(
  Layer.provide([
    BrowserRouter.layer({ routes: AppRoute }),
    SsoClient.layerHttp.pipe(Layer.provide(FetchHttpClient.layer)),
    Navigation.layerBrowser
  ])
)

Layer.launch(Main).pipe(Effect.runFork)
