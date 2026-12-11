# app/

**HimaDocs**, the workshop's document portal: a Go + HTMX web app where a (fictional) student organization shares proposals, budgets, meeting notes, and a member list. The app itself is clean and production-like; the workshop's mistakes are in the cloud setup, not here. Cloud words are explained in the [README glossary](../README.md#glossary).

## Run it on your laptop

You need Docker (with Compose v2) and `make`; Go is not required. Run from the repository root:

```sh
make dev:up     # build and start on http://localhost:8080; Ctrl-C to stop
make dev:logs   # in another terminal: follow the logs
make dev:down   # stop and forget anything you uploaded
```

`docker-compose.dev.yaml` starts two containers. The portal starts with the fake documents in `seed/`, the same ones the cloud lab uses, and shows a yellow **local development** badge.

| On your laptop | In Google Cloud |
|---|---|
| `storage` container (Cloud Storage emulator) | Cloud Storage bucket |
| fixed dev-only session key | Secret Manager secret |
| `portal` container built from `app/` | Cloud Run service, image in Artifact Registry |

- Saving a file under `app/` rebuilds the portal automatically.
- If port 8080 is busy, use another one: `make dev:up PORTAL_PORT=8081`.
- On Windows, clone the repository inside your WSL home folder (for example `~/gcp-misconfiguration-workshop`), not under `/mnt/c`. WSL cannot see file changes on Windows drives, so the automatic rebuild would not trigger there.

## Users and roles

The sign-in page is a demo sign-in: no password, pick a user. The session cookie is signed (HMAC-SHA256) with `SESSION_KEY`, expires after 8 hours, and is `HttpOnly`, `SameSite=Lax`, and `Secure` over HTTPS, so it cannot be faked or edited.

| User | Role | Can |
|---|---|---|
| `ayu` | editor | browse, preview, download, upload, delete |
| `bima` | viewer | browse, preview, download |

## Routes

| Route | Purpose | Who |
|---|---|---|
| `GET /` | Dashboard: document count, total size, recent files | Signed in |
| `GET /files` | Search and sort the document list | Signed in |
| `GET /file?name=` | Document detail with a text preview (up to 64 KiB) | Signed in |
| `GET /download?name=` | Download a document (always as an attachment) | Signed in |
| `GET /activity` | Last 20 actions, refreshed every 15 seconds | Signed in |
| `GET /admin` | Settings summary; editors also get delete buttons | Signed in |
| `GET/POST /upload` | Upload form and upload, up to 10 MiB | Editor |
| `POST /admin/delete` | Delete one document | Editor |
| `GET/POST /login` | Demo sign-in | Anyone |
| `POST /logout` | Sign out | Anyone |
| `GET /health` | `{"status":"ok"}` and nothing else | Anyone |
| `GET /static/` | CSS and htmx built into the binary | Anyone |

Request rules:

- Signed-out browsers are redirected to `/login`; signed-out HTMX requests get HTTP 401 with `HX-Redirect: /login`.
- A viewer who tries to upload or delete gets HTTP 403.
- Document names that are empty, start with `/`, contain a backslash, a `..` segment, or a control character, or are longer than 1024 bytes get HTTP 400, before storage is contacted.
- Uploads over 10 MiB get HTTP 413 and nothing is stored.
- Requests that change something (sign-in, sign-out, upload, delete) from another site get HTTP 403.
- Every response carries a Content-Security-Policy that allows only the portal's own scripts and styles, plus `X-Content-Type-Options: nosniff`, `Referrer-Policy: same-origin`, and `X-Frame-Options: DENY`.

The portal loads one HTMX page and swaps in small parts built on the server. A request with `HX-Request: true` gets only the part; opening the same route directly returns the full page.

## Settings

| Setting | Meaning |
|---|---|
| `BUCKET_NAME` | The documents bucket. Required. |
| `SESSION_KEY` | Key that signs the session cookie, at least 32 bytes. Required outside development. On Cloud Run it comes from Secret Manager. |
| `APP_ENV` | `development` turns on the local badge and a public dev-only session key. |
| `PORT` | Listening port. Default `8080`. |

The portal refuses to start, with a JSON error naming the setting, when a required setting is missing. `STORAGE_EMULATOR_HOST` (set by the compose file) points the storage client at the emulator; otherwise it signs in with Application Default Credentials, which on Cloud Run is the service's runtime identity. The app reads no key file.

## Logs and health

Each request writes one JSON line to stdout with `severity`, `message`, `method`, `path`, `status`, `latency_ms`, and `user`, which Cloud Logging understands. Cookies, session keys, and query strings are never logged. `GET /health` is the liveness check (Cloud Run reserves `/healthz`).

## Code layout

```
app/
├── cmd/portal/main.go        # reads settings, connects the parts, starts the server
├── internal/
│   ├── config/               # settings from environment variables; fails fast when one is missing
│   ├── auth/                 # demo users and roles, signed session cookie, sign-in guards
│   ├── objectname/           # rules for safe document names
│   ├── portal/               # routes, handlers, middleware (logs, security headers), templates
│   │   ├── templates/        # shared layout plus one template per page
│   │   └── static/           # app.css and htmx.min.js (htmx 2.0.11, vendored)
│   └── storage/              # Cloud Storage access; uses the emulator when STORAGE_EMULATOR_HOST is set
├── Dockerfile                # cross-compiled build, distroless runtime with only the binary
├── go.mod
└── go.sum
```

Package direction is one-way: `cmd/portal` imports `config`, `auth`, `portal`, and `storage`; `portal` imports `auth`, `objectname`, and `storage`. Templates, CSS, and htmx are embedded in the binary, so there is no frontend build.

## Container image

The `Dockerfile` cross-compiles on the builder's own CPU (fast on arm64 laptops and on Cloud Build) and copies only the binary into `gcr.io/distroless/static-debian12:nonroot`. In the cloud lab, `make lab:apply` builds it in Cloud Build and pushes it to Artifact Registry; see [terraform/README.md](../terraform/README.md#image-and-deploy).

## Tests and checks

Run from the repository root; these need Go but no Google Cloud access.

| Command | What it does |
|---|---|
| `make app:test` | `go vet` and `go test` |
| `make app:fmt` | Fails if any file needs `gofmt` |
| `make app:build` | `go build` |
| `make check:local` | Terraform fmt/validate plus all the Go checks; passes at every stage of the workshop |
| `make app:deploy` | Rebuilds the image and rolls it out to your lab (changes Google Cloud) |

The tests run against an in-memory fake store, so they never depend on the lab or its misconfigurations.
