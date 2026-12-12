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
| fixed dev-only session key | Secret Manager secret `doc-portal-session-key` |
| fixed dev-only accounts (`ayu-local-dev`, `bima-local-dev`) | Secret Manager secret `doc-portal-accounts` (password hashes) |
| `portal` container built from `app/` | Cloud Run service, image in Artifact Registry |

- Saving a file under `app/` rebuilds the portal automatically.
- If port 8080 is busy, use another one: `make dev:up PORTAL_PORT=8081`.
- On Windows, clone the repository inside your WSL home folder (for example `~/gcp-misconfiguration-workshop`), not under `/mnt/c`. WSL cannot see file changes on Windows drives, so the automatic rebuild would not trigger there.

## Users and roles

Sign in with a username and password. There are two fixed accounts:

| User | Role | Can |
|---|---|---|
| `ayu` | editor | browse, preview, download, upload, delete |
| `bima` | viewer | browse, preview, download |

- **Passwords.** In a cloud lab, Terraform generates a random password for each account and stores only their bcrypt hashes in the secret `doc-portal-accounts`. Run `make lab:passwords` to see yours; don't show its output on a projector. On your laptop the passwords are `ayu-local-dev` and `bima-local-dev`, and the local sign-in page lists them.
- **Checks.** Passwords are compared against salted bcrypt hashes (cost 10 or more). An unknown username and a wrong password get the same message, "Wrong username or password.", and take the same time.
- **Throttling.** After 5 failed attempts for one username from one browser or network within 15 minutes, further attempts get HTTP 429 until the window ends. A browser where an account has signed in before gets a signed `portal_device` cookie for that account, so its attempts at that same account are counted separately from everyone else on the same network. The cookie gives no extra attempts at any other account, and one browser or network can try at most 20 different usernames per 15 minutes, so flooding the throttle neither unlocks an account nor locks anyone else out.
- **Return to the page you asked for.** A signed-out visit to a page sends you to `/login?next=…`, and you land back on that page after signing in. Only paths on the portal itself are accepted.
- **Session cookie.** It is signed (HMAC-SHA256) with `SESSION_KEY`, expires after 8 hours, and is `HttpOnly`, `SameSite=Lax`, and `Secure` over HTTPS. It is accepted only while its account still exists with the same role. Without the key it cannot be faked or edited.
- **Rotating passwords.** Replace the password in Terraform and bump the secret version, then redeploy: `terraform -chdir=terraform apply -replace='random_password.portal["ayu"]'` after raising `secret_data_wo_version` in `terraform/accounts.tf`.

## Routes

| Route | Purpose | Who |
|---|---|---|
| `GET /` | Dashboard: document count, total size, recent files | Signed in |
| `GET /files` | Search and sort the document list | Signed in |
| `GET /file?name=[&view=raw]` | Document detail with a preview of the first 64 KiB: a table for CSV (`view=raw` shows the text), numbered lines for text, the image for a PNG, JPEG, GIF or WebP up to 1 MiB | Signed in |
| `GET /download?name=` | Download a document (always as an attachment) | Signed in |
| `GET /activity` | Last 20 actions, refreshed every 15 seconds | Signed in |
| `GET /admin` | Settings summary; editors also get delete buttons | Signed in |
| `GET/POST /upload` | Upload form and upload, up to 10 MiB | Editor |
| `POST /admin/delete` | Delete one document | Editor |
| `GET/POST /login[?next=]` | Sign-in form and password check; returns to `next` (a portal path) | Anyone |
| `POST /logout` | Sign out | Anyone |
| `GET /health` | `{"status":"ok"}` and nothing else | Anyone |
| `GET /static/` | CSS and htmx built into the binary | Anyone |

Request rules:

- Signed-out browsers are redirected to `/login?next=<the page>`; signed-out HTMX requests get HTTP 401 with `HX-Redirect: /login`.
- A sign-in with empty fields gets HTTP 400, wrong credentials HTTP 401, and too many failures HTTP 429 with `Retry-After`.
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
| `PORTAL_ACCOUNTS` | The accounts as JSON: `{"accounts":[{"username":"ayu","role":"editor","hash":"$2a$10$…"}]}`. Hashes must be bcrypt with cost 10 or more, and at least one account must be an editor. Required outside development. On Cloud Run it comes from the secret `doc-portal-accounts`. |
| `APP_ENV` | `development` turns on the local badge, a public dev-only session key and, when `PORTAL_ACCOUNTS` is unset, the dev accounts. |
| `PORT` | Listening port. Default `8080`. |

The portal refuses to start, with a JSON error naming the setting, when a required setting is missing or invalid. That includes a `PORTAL_ACCOUNTS` with a plain password instead of a hash. An older lab that gets a new image before its Terraform is updated (for example `make app:deploy` alone) therefore fails at start, and Cloud Run keeps serving the previous revision: run `make lab:apply`, which applies Terraform before it deploys. `STORAGE_EMULATOR_HOST` (set by the compose file) points the storage client at the emulator; otherwise it signs in with Application Default Credentials, which on Cloud Run is the service's runtime identity. The app reads no key file.

## Logs and health

Each request writes one JSON line to stdout with `severity`, `message`, `method`, `path`, `status`, `latency_ms`, and `user`, which Cloud Logging understands. A failed sign-in also writes a `sign-in failed` line with the username and a reason (`unknown`, `wrong` or `throttled`). Cookies, passwords, session keys, and query strings are never logged. `GET /health` is the liveness check (Cloud Run reserves `/healthz`).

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
