# 07 — HTTP API

The routes are the table in `internal/interfaces/rest/router`. Every row here is also a line in that package's route test.

OpenID Connect endpoints follow the specification and sit at the root. Their rows are added with the feature that builds them.

## System

| Method | Path | Auth | Success | Notes |
|---|---|---|---|---|
| GET | `/healthz` | public | 204 | the readiness probe |
