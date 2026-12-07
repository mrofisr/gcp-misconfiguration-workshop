# GCP Misconfiguration Workshop (Gemini)

A 90-minute, hands-on workshop for people who have never used cloud before. You start with a realistic document portal and a Google Cloud environment that are **insecure on purpose**. You find the problems with **Gemini 4 in the Antigravity CLI**, fix two of them, and check your work with `gcloud`.

## Participants: start here

1. Run the checkup first. It only reads; it changes nothing.
   - macOS/Linux: from the repository root, `make doctor`
   - Windows: use WSL or Git Bash and run the same `make doctor`
2. Follow the walkthrough your facilitator gives you during the session.
3. The code you inspect is in `app/` and `terraform/`. The command reference below is the same one the facilitator uses.

## What you need

Nothing from Google Cloud. The organizer gives you a ready **lab project** and a copy of this repository. Bring a laptop with internet access.

The first 10 minutes are for installing the Antigravity CLI and signing in. Everything else is ready.

In this guide, a **bucket** is a storage folder in the cloud. **IAM** is the set of rules that say who can do what. A **service account** is a robot user for the app. **Cloud Run** is the service that runs the app.

## Learning objectives

| Objective | Where it is practiced |
|---|---|
| Say what a cloud bucket and an IAM permission are in plain language | Facilitator walkthrough and the `terraform/` files |
| Run the setup check (`doctor`) and read its result | `make doctor` |
| Ask Gemini 4 to review code and explain a security problem simply | Review prompts during the session |
| Inspect a live bucket, IAM policy, and Cloud Run service with `gcloud` | Live inspection steps |
| Fix a public bucket and a permission that is too broad | Fix one |
| Remove a key written into the code and unsafe request handling from the app | Fix two |
| Check both fixes and remove the lab resources | Verification and `make destroy` |

## Cost and access

- The **lab project** and its **$5 credit** belong to the organizer. You do not create a billing account, project, or API.
- The app runs on Cloud Run. It can stop completely when no one uses it and never runs more than one copy. It is deleted at the end.
- **Gemini 4 in Antigravity needs a Google AI subscription.** That is separate from the $5 Google Cloud credit and is not paid from it. If you do not have access, the facilitator will show the prompts.

## Commands on every platform

All four commands are available to everyone:

| Command | What it does | Changes Google Cloud? |
|---|---|---|
| `doctor` | Checks tools, sign-in, and resources that should be ready | No |
| `plan` | Shows what the cloud setup would create | No |
| `apply` | Creates the lab resources with Terraform, then deploys the portal code | Yes |
| `destroy` | Removes the lab resources, including Cloud Run, with Terraform | Yes |

Run every command from the repository root:

| Platform | How to run a command |
|---|---|
| macOS / Linux | `make doctor`, `make plan`, `make apply`, `make destroy` |
| Windows | Use WSL or Git Bash, then run the same `make` commands |

`make` calls the shared scripts in `scripts/`. There is no separate `task` command.

Terraform **creates, changes, and deletes** the Cloud Run service. `apply` still builds and deploys the app code to that service. It does not create a second service, bucket, or service account. Terraform does not control the deployed image, so a later `make plan` does not try to undo it.

Facilitators can skip the typing prompt with `make apply ARGS=--yes`. The lab project check still runs, and a wrong project always stops the command.

## Repository layout

| Path | What it is | Who needs it |
|---|---|---|
| `app/` | The Go + HTMX document portal | Participants |
| `terraform/` | The insecure cloud setup | Participants |
| `scripts/` | The code behind `doctor`, `plan`, `apply`, and `destroy` | Participants |
| `Makefile` | The four commands, for macOS, Linux, WSL, and Git Bash | Participants |
| `.agents/` | The Antigravity tool setup | Participants |
| `.env.example` | The example settings file. Copy it to `.env` | Participants |

`openspec/` and `.env` are local-only. They are not tracked in this repository, so they are absent from a clone. `openspec/` holds planning notes for maintainers. `.env` holds your local project settings.

The slide deck and its agenda (`outline.md`) are not in this source tree. They are kept on the `gh-pages` branch, which publishes the deck. Switch to that branch to present or edit it.

### Terraform layout

`terraform/` is one flat root module. There is no `terraform/modules/` directory.

| File | Owns |
|---|---|
| `main.tf` | The Google provider setup and the shared names for the bucket, service, and service account |
| `versions.tf` | The Terraform and Google provider version limits |
| `variables.tf` | `project_id`, `prefix`, `region`, and `memory` |
| `outputs.tf` | The bucket name, service account email, service name, and service URL |
| `gcs.tf` | The Cloud Storage bucket and its public-access setting |
| `iam.tf` | The public bucket access, the service account, the project role, and the key |
| `cloud_run.tf` | The Cloud Run service and who can call it |

Every resource name is derived from `var.prefix` in the `main.tf` shared values, so changing the prefix renames the bucket and service together.

### App layout

```
app/
├── cmd/
│   └── main.go              # settings, startup, and connecting the parts
├── internal/
│   ├── portal/
│   │   ├── portal.go        # server setup and route table
│   │   ├── handlers.go      # dashboard, files, file, upload, activity, admin, login, health
│   │   ├── render.go        # page templates and part-page rendering
│   │   ├── activity.go      # list of recent actions, kept in memory
│   │   ├── activity_test.go
│   │   ├── handlers_test.go
│   │   ├── routes_test.go
│   │   ├── templates/       # shared layout plus one template per view
│   │   └── static/app.css
│   ├── security/
│   │   ├── security.go      # current user, who can do what, and file-name checks
│   │   └── security_test.go
│   └── storage/
│       ├── store.go         # ObjectStore interface and data types
│       ├── gcs.go           # Cloud Storage implementation
│       └── client.go        # client creation and the key path
├── keys/lab-key.json        # fake placeholder until fix two
├── Dockerfile
├── go.mod
└── go.sum
```

Package direction is one-way: `cmd` imports `portal`, `portal` imports `security` and `storage`, and `security` and `storage` do not import each other. `cmd/main.go` only connects the parts.

### Portal routes

| Route | Purpose | Sign-in |
|---|---|---|
| `GET /` | Dashboard with file count, total size, and recent files | Required |
| `GET /files` | Searchable, sortable file list; part of the page | Required |
| `GET /file?name=` | File detail with text preview and download link | Required |
| `GET /download?name=` | Download a file | Required |
| `GET/POST /upload` | Upload form and 10 MiB upload | Required |
| `GET /activity` | Last 20 list, view, upload, and delete actions; auto-refresh | Required |
| `GET /admin` | Settings summary and delete form | Required |
| `POST /admin/delete` | Delete one file | Required |
| `GET/POST /login` | Choose `allowed` or `guest`; set the lab cookie | Not required |
| `POST /logout` | Clear the lab cookie | Not required |
| `GET /health` | JSON health response; `/healthz` is a local-only alias because Cloud Run reserves that path | Not required |
| `GET /static/` | CSS built into the app | Not required |

The portal loads one HTMX page and swaps in small parts built on the server. Navigation, search, activity refresh, and admin delete update `#main`. A request with the `HX-Request` header gets only the part. Opening the same route directly returns the full page with the shared layout. Templates and CSS are built into the Go binary, so there is no frontend build and no asset copy at runtime.

The activity feed is a short list of 20 actions, kept in memory. It starts empty whenever the app restarts.

## Heads-up

- **Danger: the lab code is insecure on purpose.** Deploy it only into your **lab project**, which is the Google Cloud project the organizer gave you. Never deploy it into your own project.
- Any `lab-key*.json` file in this repo is a **fake placeholder**, not a real key. Do not treat it as a secret or copy it into your own code.
- `doctor` and `plan` only read. `apply` creates resources and deploys the app. `destroy` removes them. `apply` and `destroy` check the lab project and ask you to confirm before they change anything.

## The vulnerable starter

> **Danger: this code is insecure on purpose. Only deploy it into the lab project, never your own project.**

The lab code at the repository root is insecure on purpose. It is the starting point for the workshop. Do not deploy it outside the lab project.

It contains:

- `terraform/` holds a flat set of files that creates a Cloud Storage bucket, public access, a robot user (service account), a very broad permission, a downloadable key, and the Cloud Run service.
- `app/` holds a Go + HTMX document portal with a dashboard, searchable file list, previews, uploads, activity, admin delete, and a lab user sign-in.
- `Makefile` gives you the four commands: `doctor`, `plan`, `apply`, `destroy`.
- `.agents/` holds the Antigravity tool setup. Copy `mcp_config.json` to `~/.gemini/config/` during setup. It contains no keys.

### The vulnerabilities you will find

| # | Where | What is wrong | Minimal fix |
|---|---|---|---|
| 1 | `terraform/gcs.tf` | `public_access_prevention = "inherited"` means no rule stops a bucket from becoming public. | Set it to `"enforced"`. |
| 2 | `terraform/iam.tf` | `allUsers` has `roles/storage.objectViewer`, so anyone can read files. | Delete that resource. |
| 3 | `terraform/iam.tf` | The service account gets `roles/owner` on the whole project. | Delete the project role and add `roles/storage.objectAdmin` for the lab bucket only. |
| 4 | `terraform/iam.tf`, `app/keys/lab-key.json`, `app/Dockerfile` | A service account key that never expires is created and copied into the image. | Delete the key resource, the placeholder key file, and the `COPY` line. |
| 5 | `app/internal/storage/client.go` | The key path written into the code is used before the cloud's built-in sign-in. | Remove the key block and use the built-in sign-in only: `storage.NewClient(ctx)`. |
| 6 | `app/internal/security/security.go` | `RequireAllowedUser` lets every request through. | Require the `allowed` lab user; reject `guest` with HTTP 403. |
| 7 | `app/internal/security/security.go` | `SafeObjectName` accepts every name from the request. | Reject empty names, names that start with `/`, names with a backslash, and names with `..`; return HTTP 400. |

The workshop fixes **#1 to #3 as fix one** and **#4 to #7 as fix two**. Fix one changes Terraform. Fix two changes Terraform, the placeholder key, and the two helpers. Every portal view still works for the `allowed` user after both fixes. No other fix is needed, and neither fix adds a new billable resource.

### Local checks (no Google Cloud account needed)

```sh
terraform -chdir=terraform fmt -check
terraform -chdir=terraform init -backend=false
terraform -chdir=terraform validate
cd app && gofmt -l . && go vet ./... && go test ./... && go build ./...
```

`terraform plan` needs lab sign-in and a configured project. The commands above check the setup without changing anything.

### Configuration

Copy `.env.example` to `.env` and fill in the lab project ID from the organizer. The commands read that file and pass the values to Terraform and Cloud Run. No password or key is stored in `.env`.
