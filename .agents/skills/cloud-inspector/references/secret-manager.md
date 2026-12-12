# Secret Manager

**Why the portal uses it:** the portal signs every login cookie with a secret key, so nobody can fake being `ayu`. The key lives in Secret Manager (a vault), and Cloud Run hands it to the portal when it starts. The key is not in the code or in the container image. A second secret holds the sign-in accounts as password hashes; only the portal's robot can read it.

Values below come from `make lab:info`: `<project>`, `<secret_name>`, `<runtime_service_account>`.

## SM-1

- **Title:** Portal robot can read every secret
- **Status when broken:** FAIL
- **Plain language:** The portal's robot may read every secret in the whole project, not just the two it needs. Anything that can act as the robot, such as a leaked robot key, can read the session key, make its own login cookie and sign in to the portal as anyone, without a password. The robot already has read access to its own two secrets, so the project-wide grant adds risk and nothing else.
- **Analogy:** The cleaner needs the key to two offices, but was handed the master key to the whole building.

**Check (read-only):**

```sh
gcloud projects get-iam-policy <project> --flatten="bindings[].members" --filter="bindings.members=serviceAccount:<runtime_service_account> AND bindings.role=roles/secretmanager.secretAccessor" --format="value(bindings.role)"
```

- **Pass condition:** the command prints nothing.
- **Evidence to quote when it fails:** `roles/secretmanager.secretAccessor`

To see that the robot keeps access to its own secret (read-only):

```sh
gcloud secrets get-iam-policy <secret_name> --project=<project> --flatten="bindings[].members" --format="value(bindings.role,bindings.members)"
```

**Live fix:**

```sh
gcloud projects remove-iam-policy-binding <project> --member=serviceAccount:<runtime_service_account> --role=roles/secretmanager.secretAccessor --format=none
```

After the fix, open the portal and sign in. It still works: Cloud Run reads the two secrets with the robot's per-secret grants.

**Terraform change:** in `terraform/secrets.tf`, delete the whole block that follows `# lab-misconfig: SM-1`, including the marker line:

```hcl
# lab-misconfig: SM-1
resource "google_project_iam_member" "app_all_secrets" {
  project = var.project_id
  role    = "roles/secretmanager.secretAccessor"
  member  = google_service_account.app.member
}
```

**Talking point:** grant access on the secret, not on the project. A project-wide grant also covers every secret anyone adds later.
