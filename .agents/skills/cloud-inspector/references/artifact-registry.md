# Artifact Registry

**Why the portal uses it:** Cloud Run does not run source code directly. Cloud Build packs the portal into a container image (a ready-to-run box), and Artifact Registry stores that image. Cloud Run pulls the image from there.

Values below come from `make lab:info`: `<project>`, `<region>`, `<repository>`.

## AR-1

- **Title:** Public image repository
- **Status when broken:** FAIL
- **Plain language:** Anyone on the internet can download the portal's container image. An attacker can study exactly what you run, look for weak spots offline, and copy anything that was accidentally packed inside.
- **Analogy:** You keep the factory blueprints of your product in a public library.

**Check (read-only):**

```sh
gcloud artifacts repositories get-iam-policy <repository> --location=<region> --project=<project> --flatten="bindings[].members" --filter="bindings.members=allUsers OR bindings.members=allAuthenticatedUsers" --format="value(bindings.role,bindings.members)"
```

- **Pass condition:** the command prints nothing.
- **Evidence to quote when it fails:** `roles/artifactregistry.reader	allUsers`

**Attacker view:** `make attack:registry` lists the image tags without signing in. It prints `EXPOSED` before the fix and `BLOCKED` after it.

**Live fix:**

```sh
gcloud artifacts repositories remove-iam-policy-binding <repository> --location=<region> --project=<project> --member=allUsers --role=roles/artifactregistry.reader --format=none
```

**Terraform change:** in `terraform/registry.tf`, delete the whole block that follows `# lab-misconfig: AR-1`, including the marker line:

```hcl
# lab-misconfig: AR-1
resource "google_artifact_registry_repository_iam_member" "public_pull" {
  location   = google_artifact_registry_repository.app.location
  repository = google_artifact_registry_repository.app.name
  role       = "roles/artifactregistry.reader"
  member     = "allUsers"
}
```

**Talking point:** the portal keeps working after the fix. Cloud Run pulls images from your own project with its own Google-managed identity, so it never needed public access.
