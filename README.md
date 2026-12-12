# HimaDocs: GCP Misconfiguration Workshop

A 90-minute, hands-on workshop for students and anyone new to the cloud. You run a real document portal, **HimaDocs**, in your own Google Cloud project. The cloud setup has six security mistakes made on purpose. With **agy** (the Antigravity CLI) and its `/cloud-inspector` skill, you find each mistake, see why it is dangerous, fix it live, and then make the fix permanent in Terraform.

Everyone works through the same six findings and ends with the same result: `Fixed: 6/6`.

New to the cloud? Every cloud word on this page (project, bucket, IAM, robot, Terraform, drift, ...) is explained in the [Glossary](#glossary).

## What you will do

1. **See the app.** HimaDocs runs on a laptop first, so you know what it does: a student organization shares proposals, budgets, and a member list (all fake).
2. **Meet the cloud stack.** The same app on Google Cloud uses five services. [docs/architecture.md](docs/architecture.md) explains why the app needs each one.
3. **Create your lab.** `make lab:apply` builds everything in your project, including the six mistakes. `make lab:passwords` then shows the portal sign-in passwords for `ayu` and `bima`.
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

   **Windows:** use WSL (Ubuntu) for everything if you can. Install gcloud, Terraform, and make **inside WSL**, not the Windows versions (the Windows gcloud is very slow when called from WSL), and clone the repository inside your WSL home folder, not under `/mnt/c`. No WSL? Use the [PowerShell path](#windows-without-wsl-powershell) below instead.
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

### Windows without WSL (PowerShell)

WSL is still the recommended path. If you cannot use it, `lab.ps1` runs the same commands in PowerShell. It works with the built-in Windows PowerShell 5.1 and with PowerShell 7.

1. **Install the Windows versions** of [gcloud CLI](https://cloud.google.com/sdk/docs/install), [Terraform](https://developer.hashicorp.com/terraform/install) 1.11 or newer, [Git for Windows](https://git-scm.com/download/win), and **agy**. Optional: [Docker Desktop](https://docs.docker.com/desktop/setup/install/windows-install/), only to run the portal on your laptop. You don't need `make`.
2. **Allow local scripts** once, in PowerShell:

   ```powershell
   Set-ExecutionPolicy -Scope CurrentUser RemoteSigned
   ```

   If you'd rather not change that setting, run each command as `powershell -ExecutionPolicy Bypass -File .\lab.ps1 <command>` instead. If you downloaded the repository as a ZIP instead of `git clone`, also run `Unblock-File .\lab.ps1` once.
3. **Sign in** with the same three `gcloud` commands as in step 4 above.
4. **Get the lab and set your project:**

   ```powershell
   git clone <repository-url> gcp-misconfiguration-workshop
   cd gcp-misconfiguration-workshop
   Copy-Item terraform\terraform.tfvars.example terraform\terraform.tfvars
   notepad terraform\terraform.tfvars   # project_id = "YOUR_PROJECT_ID"
   ```

5. **Check:** run `.\lab.ps1 check:doctor` and fix every `FAIL`.

On this path, read every `make <command>` in this guide as `.\lab.ps1 <command>`, and `ID=<ID>` as `-Id <ID>`. For example, `make lab:score ID=GCS-1` becomes `.\lab.ps1 lab:score -Id GCS-1`.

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

Every command is a `make` target, run from the repository root. Run `make` on its own to see this list. On Windows, use WSL (Git Bash has no `make`). Windows without WSL: each command below is also `.\lab.ps1 <command>` (for example `.\lab.ps1 lab:score`, and `-Id <ID>` for `ID=<ID>`, `-Yes` for `ARGS=--yes`); run `.\lab.ps1` on its own to see the list. See [Windows without WSL](#windows-without-wsl-powershell).

| Command | What it does | Changes Google Cloud? |
|---|---|---|
| `make check:doctor` | Checks tools, sign-in, project, and billing | No |
| `make lab:apply` | Creates your lab and deploys the portal (one prompt) | Yes |
| `make lab:info` | Shows your lab's names and portal URL | No |
| `make lab:passwords` | Shows the portal sign-in passwords for `ayu` and `bima` (don't show it on a projector) | No |
| `make lab:score` | Scoreboard: which misconfigurations are fixed | No |
| `make lab:score ID=<ID>` | Re-checks one finding, by the ID agy reports | No |
| `make attack:bucket` | What can a stranger download from the bucket? | No |
| `make attack:registry` | Can a stranger list your container images? | No |
| `make terraform:plan` | Does Terraform match the cloud? | No |
| `make lab:reset` | Undoes your fixes: back to the fresh, misconfigured lab | Yes |
| `make lab:destroy` | Removes the whole lab | Yes |

Commands that change Google Cloud first check that gcloud points at your lab project, then ask you to type the project ID. `ARGS=--yes` skips only the typing; a wrong project always stops the command.

## Local development

Want to see the app before the cloud? With Docker and `make` (no Google Cloud, no Go):

```sh
make dev:up     # http://localhost:8080; sign in as ayu (editor) or bima (viewer), passwords on the page; Ctrl-C to stop
make dev:down   # stop and forget local uploads
```

Details (emulator, other ports, Windows notes) are in [app/README.md](app/README.md#run-it-on-your-laptop).

## Repository layout

| Path | What it is |
|---|---|
| [`app/`](app/README.md) | The HimaDocs portal (Go + HTMX) and how to run it locally |
| [`terraform/`](terraform/README.md) | The lab's cloud setup, with the six intentional misconfigurations |
| [`.agents/skills/cloud-inspector/`](.agents/skills/cloud-inspector/README.md) | The agy skill and the misconfiguration catalog |
| [`docs/`](docs/) | [Architecture tour](docs/architecture.md), [the portal's own security](docs/app-security.md) and [facilitator runbook](docs/facilitator.md) |
| `seed/` | Fake documents loaded into the portal, locally and in the cloud |
| `docker-compose.dev.yaml` | Local development: portal plus Cloud Storage emulator |
| `Makefile` | Every command |

Each folder's README is its maintainer guide; the skill README explains how to add a finding. `openspec/` and `terraform/terraform.tfvars` are local-only and not tracked. The slide deck lives on the `gh-pages` branch.

## Heads-up

- **The lab's cloud setup is misconfigured on purpose.** Apply it only to the workshop project you created for it, never to a project with real data.
- **Every document is fake.** The names and phone numbers in `seed/` are invented.
- **Terraform state is a secret too.** `terraform/terraform.tfstate` on your laptop can hold sensitive values the lab creates. It is git-ignored: never commit or share it.
- **Upload only fake files.** The portal is public on the internet during the session.

## Cost and teardown

The lab costs a few cents at most, well under the $5 credit: Cloud Run scales to zero and runs at most one copy, and Cloud Build, Artifact Registry, Secret Manager, and Cloud Storage usage stays within their free tiers.

At the end, always run `make lab:destroy`. It removes every lab resource and then checks that nothing is left. To be completely sure nothing is ever billed, you can also delete the whole project: `gcloud projects delete YOUR_PROJECT_ID`. If you skip teardown, the lab keeps a small amount of storage (a few megabytes) that slowly uses your credit, and the portal stays public on the internet.
