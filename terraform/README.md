# terraform/

The cloud setup for the HimaDocs lab. It is **misconfigured on purpose**: apply it only to the workshop project you created for it, never to a project with real data. Cloud words are explained in the [README glossary](../README.md#glossary).

You normally do not run Terraform by hand. `make lab:apply` runs it for you, then builds and deploys the portal.

## Inputs

Set these in `terraform/terraform.tfvars` (copy `terraform.tfvars.example`).

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `project_id` | yes | | Your workshop project ID |
| `region` | no | `us-central1` | One of `us-central1`, `us-east1`, `us-west1`, `europe-west1`, `asia-southeast1`, `asia-southeast2` |
| `memory` | no | `256Mi` | Portal memory: `128Mi`, `256Mi`, or `512Mi` |

## Resource names

Every name is fixed or derived from `project_id` (see `locals.tf`), so all participants get the same names.

| Resource | Name |
|---|---|
| Cloud Run service | `doc-portal` |
| Portal robot (runtime service account) | `doc-portal-app` |
| Build robot | `doc-portal-build` |
| Session-key secret | `doc-portal-session-key` |
| Artifact Registry repository | `doc-portal` |
| Documents bucket | `<project_id>-doc-portal-docs` |
| Build staging bucket | `<project_id>-doc-portal-build` |

Every resource that supports labels gets `workshop=gcp-misconfig` and `managed-by=terraform`.

## Files

One flat root module; there is no `modules/` directory.

| File | Owns |
|---|---|
| `versions.tf` | Terraform 1.11+ and the pinned providers |
| `providers.tf` | The Google provider and the labels on every resource |
| `variables.tf` | `project_id`, `region`, and `memory`, with validation |
| `locals.tf` | Resource names, labels, and the list of APIs |
| `apis.tf` | Turning on the Google APIs the lab needs (left on after destroy) |
| `storage.tf` | The documents bucket and who may read it |
| `iam.tf` | The portal's robot (runtime service account) |
| `secrets.tf` | The session-key secret |
| `registry.tf` | The Artifact Registry repository for the portal image |
| `build.tf` | The build robot and the build staging bucket |
| `run.tf` | The Cloud Run service (public on purpose: it is a website) |
| `outputs.tf` | Names and the portal URL, used by `make lab:info` |

## The intentional misconfigurations

Each one is marked with a `# lab-misconfig: <ID>` comment directly above the resource or attribute that creates it. The comment says nothing more, so the finding is discovered in the cloud, not in the code.

| ID | File | What the marker points at |
|---|---|---|
| GCS-1 | `storage.tf` | `allUsers` can read the documents bucket |
| GCS-2 | `storage.tf` | `public_access_prevention = "inherited"` |
| IAM-1 | `iam.tf` | The portal robot is project Owner |
| IAM-2 | `iam.tf` | A user-managed key for the portal robot |
| SM-1 | `secrets.tf` | `allAuthenticatedUsers` can read the session key |
| AR-1 | `registry.tf` | `allUsers` can pull from the image repository |

The narrow permissions the portal really needs (`roles/storage.objectUser` on the bucket, `roles/secretmanager.secretAccessor` on the secret) exist from the first apply, next to the resources they cover. So every fix only removes something or changes one attribute, and the portal keeps working after each fix. Nothing references a marked block, so deleting one always validates. The canonical fixes are in [`terraform-fixes.patch`](../.agents/skills/cloud-inspector/references/terraform-fixes.patch).

The Cloud Run `allUsers` invoker in `run.tf` is **not** a misconfiguration: the portal is a website. It has no marker.

## Image and deploy

Terraform creates the Cloud Run service with a placeholder image. `make lab:apply` then:

1. uploads the fake documents from `seed/` (not Terraform-managed, so deleting them in the portal causes no drift);
2. builds the image from `app/` in Cloud Build, as the build robot, staging the source in the build bucket;
3. rolls the image out with `gcloud run services update`.

Terraform ignores the container image and the client fields that the deploy sets, so `make terraform:plan` reports no changes right after `make lab:apply`.

## Secrets and state

- The session key is generated during apply as an ephemeral value and written with `secret_data_wo` (write-only). It never appears in Terraform state.
- The robot key from IAM-2 **does** land in `terraform.tfstate` until it is fixed. State files are secrets: they are git-ignored, so never commit or share them.

## Commands

Run from the repository root.

| Command | What it does | Changes Google Cloud? |
|---|---|---|
| `make terraform:plan` | Compares Terraform with your cloud | No |
| `make lab:apply` | Applies Terraform, uploads seed files, builds and deploys the portal | Yes |
| `make lab:reset` | Restores `terraform/*.tf` from git and re-applies the misconfigured lab | Yes |
| `make lab:destroy` | Destroys everything and checks for leftovers | Yes |
| `make terraform:init` / `terraform:fmt` / `terraform:validate` / `terraform:outputs` | Usual Terraform chores | No |
| `make terraform:apply` / `terraform:destroy` | Terraform only, no image build | Yes |
| `make check:solution` | Catalog guard (see the [skill README](../.agents/skills/cloud-inspector/README.md)) | No |
