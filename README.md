# HimaDocs: GCP Misconfiguration Workshop

A 90-minute, hands-on workshop for students and anyone new to the cloud. You run a real document portal, **HimaDocs**, in your own Google Cloud project. The cloud setup has six security mistakes made on purpose. With **agy** (the Antigravity CLI) and its `/cloud-inspector` skill, you find each mistake, see why it is dangerous, fix it live, and then make the fix permanent in Terraform.

Everyone works through the same six findings and ends with the same result: `Fixed: 6/6`.

New to the cloud? Every cloud word on this page (project, bucket, IAM, robot, Terraform, drift, ...) is explained in the [Glossary](#glossary).

## What you will do

1. **See the app.** HimaDocs runs on a laptop first, so you know what it does: a student organization shares proposals, budgets, and a member list (all fake).
2. **Meet the cloud stack.** The same app on Google Cloud uses five services. [docs/architecture.md](docs/architecture.md) explains why the app needs each one.
3. **Create your lab.** `make lab:apply` builds everything in your project, including the six mistakes.
4. **Inspect and fix, together.** For each service, ask agy something like `/cloud-inspector please find is there any missconfig in service GCS`. agy checks your cloud with `gcloud`, explains what it found, fixes it with your OK, and shows how to make Terraform agree.
5. **Score and clean up.** `make lab:score` shows your progress; `make lab:destroy` removes everything.

## Glossary

| Term | Meaning |
|---|---|
| **Project** | Your own space in Google Cloud. Everything in the lab lives in it, and its bill is paid from your $5 credit. |
| **Bucket** | A storage folder in the cloud (Cloud Storage). HimaDocs keeps its documents in one. |
| **IAM** | The rules that say who can do what in your project. |
| **Role** | A named set of permissions in IAM, for example "can read files" or "Owner: can do everything". |
| **Service account ("robot")** | A user for an app instead of a person. HimaDocs runs as a robot, and the robot's roles decide what the app can touch. |
| **Key** | A downloadable file that lets anyone who holds it act as a robot. Dangerous when it leaks. |
| **Secret** | A private value, like a password, kept in Secret Manager (a vault). |
| **Container image** | The app packed into a ready-to-run box. It is stored in Artifact Registry. |
| **Cloud Run** | The service that runs the container and gives it a web address. |
| **Terraform** | A tool that creates cloud resources from text files (`terraform/`), so the setup is repeatable. |
| **Drift** | When the cloud and the Terraform files disagree, for example after a fix made by hand. The next Terraform run would undo the fix. |

## Pre-work: do this before the session

The session has no time for installs or billing problems. Finish these steps at home and stop when `make check:doctor` shows no `FAIL`.

1. **Redeem your $5 credit** with the link from the organizer, using a **personal** Google account (for example Gmail). This creates a billing account with the credit.
2. **Create a project with no organization.** In the [Cloud console](https://console.cloud.google.com/projectcreate), create a new project, leave "Organization" as **No organization**, and link the billing account from step 1. Write down the **project ID** (for example `hima-lab-ayu-123`).
3. **Install the tools.**
   - [gcloud CLI](https://cloud.google.com/sdk/docs/install)
   - [Terraform](https://developer.hashicorp.com/terraform/install) **1.11 or newer**
   - `make` (built in on macOS and Linux; on Windows install it in WSL with `sudo apt install make`)
   - **agy**, the Antigravity CLI ([Antigravity](https://antigravity.google/))
   - Optional: [Docker](https://docs.docker.com/get-docker/), only to run the portal on your laptop

   **Windows:** use WSL (Ubuntu) for everything. Install gcloud, Terraform, and make **inside WSL**, not the Windows versions (the Windows gcloud is very slow when called from WSL), and clone the repository inside your WSL home folder, not under `/mnt/c`.
4. **Sign in.**

   ```sh
   gcloud auth login
   gcloud auth application-default login
   gcloud config set project YOUR_PROJECT_ID
   ```

5. **Get the lab and set your project.**

   ```sh
   git clone <repository-url> gcp-misconfiguration-workshop
   cd gcp-misconfiguration-workshop
   cp terraform/terraform.tfvars.example terraform/terraform.tfvars
   # edit terraform/terraform.tfvars: project_id = "YOUR_PROJECT_ID"
   ```

6. **Check.** Run `make check:doctor` and fix every `FAIL` it reports. `WARN` lines are fine.

## During the session

Your facilitator leads each step; this is the order.

```sh
make check:doctor          # ready?
make lab:apply             # create your lab (5-7 minutes; type your project ID to confirm)
make lab:score             # expect Fixed: 0/6
make attack:bucket         # what can a stranger see? (expect EXPOSED)
agy                        # start agy in the repository folder, then:
#   /cloud-inspector please find is there any missconfig in service GCS
#   /cloud-inspector check IAM for the portal robot
#   /cloud-inspector check Secret Manager
#   /cloud-inspector check Artifact Registry
make lab:score             # expect Fixed: 6/6 and CODIFY PASS
make lab:destroy           # remove everything
```

agy asks before it runs each command. Read-only commands (`describe`, `list`, `get-iam-policy`, `make lab:score`, `make terraform:plan`) are safe to approve. agy also asks you in chat before every fix.

If agy is not available to you, follow along with your facilitator: the same check and fix commands are in `.agents/skills/cloud-inspector/references/`, and `make lab:score` works without agy.

## Commands

Every command is a `make` target, run from the repository root. Run `make` on its own to see this list. On Windows, use WSL (Git Bash has no `make`).

| Command | What it does | Changes Google Cloud? |
|---|---|---|
| `make check:doctor` | Checks tools, sign-in, project, and billing | No |
| `make lab:apply` | Creates your lab and deploys the portal (one prompt) | Yes |
| `make lab:info` | Shows your lab's names and portal URL | No |
| `make lab:score` | Scoreboard: which misconfigurations are fixed | No |
| `make lab:score ID=GCS-1` | Checks a single finding | No |
| `make attack:bucket` | What can a stranger download from the bucket? | No |
| `make attack:registry` | Can a stranger list your container images? | No |
| `make terraform:plan` | Does Terraform match the cloud? | No |
| `make lab:reset` | Undoes your fixes: back to the fresh, misconfigured lab | Yes |
| `make lab:destroy` | Removes the whole lab | Yes |
| `make dev:up` | Runs the portal on your laptop with Docker | No |
| `make dev:logs` | Follows the local portal and emulator logs | No |
| `make dev:down` | Stops the local portal and forgets local uploads | No |

Maintainer commands: `check:local`, `check:solution`, `terraform:init`, `terraform:fmt`, `terraform:validate`, `terraform:apply`, `terraform:destroy`, `terraform:outputs`, `app:fmt`, `app:test`, `app:build`, `app:deploy`.

Commands that change Google Cloud first check that gcloud points at your lab project, then ask you to type the project ID. `ARGS=--yes` skips only the typing; a wrong project always stops the command.

## Local development

You can run the whole portal on your laptop with no Google Cloud account. You need only Docker (with Compose v2) and `make`; Go is not required.

```sh
make dev:up     # build and start on http://localhost:8080; Ctrl-C to stop
make dev:logs   # in another terminal: follow the logs
make dev:down   # stop and forget anything you uploaded
```

Sign in as `ayu` (editor: can upload and delete) or `bima` (viewer: can browse and download). The portal starts with the fake documents in `seed/`, the same ones the cloud lab uses. A yellow **local development** badge shows you are not in the cloud.

| On your laptop | In Google Cloud |
|---|---|
| `storage` container (Cloud Storage emulator) | Cloud Storage bucket |
| fixed dev-only session key | Secret Manager secret |
| `portal` container built from `app/` | Cloud Run service, image in Artifact Registry |

Saving a file under `app/` rebuilds the portal automatically. If port 8080 is busy, use another one: `make dev:up PORTAL_PORT=8081`.

On Windows, clone the repository inside your WSL home folder (for example `~/gcp-misconfiguration-workshop`), not under `/mnt/c`. WSL cannot see file changes on Windows drives, so the automatic rebuild would not trigger there.

## Repository layout

| Path | What it is |
|---|---|
| `app/` | The HimaDocs portal (Go + HTMX) |
| `terraform/` | The lab's cloud setup, with the six intentional misconfigurations |
| `seed/` | Fake documents loaded into the portal, locally and in the cloud |
| `docker-compose.dev.yaml` | Local development: portal plus Cloud Storage emulator |
| `.agents/skills/cloud-inspector/` | The agy skill and the misconfiguration catalog (`references/`) |
| `docs/` | Architecture tour and facilitator runbook |
| `Makefile` | Every command |

`openspec/` and `terraform/terraform.tfvars` are local-only and not tracked. The slide deck lives on the `gh-pages` branch.

### Terraform layout

`terraform/` is one flat root module. You set only `project_id` (and optionally `region`); every resource name is derived from it, so all participants get the same names.

| File | Owns |
|---|---|
| `versions.tf` | Terraform 1.11+ and the pinned providers |
| `providers.tf` | The Google provider and the labels on every resource |
| `variables.tf` | `project_id`, `region`, and `memory`, with validation |
| `locals.tf` | Resource names, labels, and the list of APIs |
| `apis.tf` | Turning on the Google APIs the lab needs |
| `storage.tf` | The documents bucket and who may read it |
| `iam.tf` | The portal's robot (runtime service account) |
| `secrets.tf` | The session-key secret, written without entering Terraform state |
| `registry.tf` | The Artifact Registry repository for the portal image |
| `build.tf` | The build robot and the build staging bucket |
| `run.tf` | The Cloud Run service (public on purpose: it is a website) |
| `outputs.tf` | Names and the portal URL, used by `make lab:info` |

Each intentional misconfiguration is marked with a `# lab-misconfig: <ID>` comment. The image is built by Cloud Build and rolled out by `make lab:apply`; Terraform ignores the image afterwards, so `make terraform:plan` stays clean.

### App layout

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

Package direction is one-way: `cmd/portal` imports `config`, `auth`, `portal`, and `storage`; `portal` imports `auth`, `objectname`, and `storage`. The app reads no key file: on Cloud Run it signs in with the service's runtime identity.

| Setting | Meaning |
|---|---|
| `BUCKET_NAME` | The documents bucket. Required. |
| `SESSION_KEY` | Key that signs the session cookie, at least 32 bytes. Required outside development. On Cloud Run it comes from Secret Manager. |
| `APP_ENV` | `development` turns on the local badge and a public dev-only session key. |
| `PORT` | Listening port. Default `8080`. |

### Portal routes

| Route | Purpose | Who |
|---|---|---|
| `GET /` | Dashboard: document count, total size, recent files | Signed in |
| `GET /files` | Search and sort the document list | Signed in |
| `GET /file?name=` | Document detail with a text preview | Signed in |
| `GET /download?name=` | Download a document (always as an attachment) | Signed in |
| `GET /activity` | Last 20 actions, refreshed every 15 seconds | Signed in |
| `GET /admin` | Settings summary; editors also get delete buttons | Signed in |
| `GET/POST /upload` | Upload form and upload, up to 10 MiB | Editor |
| `POST /admin/delete` | Delete one document | Editor |
| `GET/POST /login` | Demo sign-in: `ayu` (editor) or `bima` (viewer) | Anyone |
| `POST /logout` | Sign out | Anyone |
| `GET /health` | `{"status":"ok"}` and nothing else | Anyone |
| `GET /static/` | CSS and htmx built into the binary | Anyone |

Signed-out browsers are redirected to `/login`; signed-out HTMX requests get HTTP 401 with `HX-Redirect`. A viewer who tries to upload or delete gets HTTP 403. Document names that are empty, start with `/`, contain a backslash, a `..` segment, or a control character, or are longer than 1024 bytes get HTTP 400. Requests that change something from another site get HTTP 403.

## Heads-up

- **The lab's cloud setup is misconfigured on purpose.** Apply it only to the workshop project you created for it, never to a project with real data.
- **Every document is fake.** The names and phone numbers in `seed/` are invented.
- **Terraform state is a secret too.** Until you fix IAM-2, `terraform/terraform.tfstate` on your laptop holds a real private key for the portal's robot. It is git-ignored: never commit or share it.
- **Upload only fake files.** The portal is public on the internet during the session.

## Cost and teardown

The lab costs a few cents at most, well under the $5 credit: Cloud Run scales to zero and runs at most one copy, and Cloud Build, Artifact Registry, Secret Manager, and Cloud Storage usage stays within their free tiers.

At the end, always run:

```sh
make lab:destroy
```

It removes every lab resource and then checks that nothing is left. To be completely sure nothing is ever billed, you can also delete the whole project: `gcloud projects delete YOUR_PROJECT_ID`. If you skip teardown, the lab keeps a small amount of storage (a few megabytes) that slowly uses your credit, and the portal stays public on the internet.

## For maintainers

```sh
make check:local      # Terraform fmt/validate and Go fmt/vet/test/build
make check:solution   # catalog guard; run on the unfixed baseline before every release
```

Both need Terraform (and `check:local` needs Go) but no Google Cloud access. `check:local` passes at every stage of the workshop, including after participants' fixes. The catalog guard (`make check:solution`) checks the unfixed baseline, so run it before you commit lab changes, not after applying fixes. It fails when a `lab-misconfig` marker, the skill references, and the `CATALOG_IDS` list in the Makefile disagree, or when `.agents/skills/cloud-inspector/references/terraform-fixes.patch` (the canonical fixes) no longer applies and validates. The facilitator runbook, including the rehearsal checklist, is in [docs/facilitator.md](docs/facilitator.md).
