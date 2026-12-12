# IAM (the portal's robot)

**Why the portal uses it:** the portal runs as a robot user (a service account). The robot's permissions decide what the portal can touch in your project. It needs to read and write documents in one bucket and read two secrets (the login-cookie key and the accounts), nothing more.

Values below come from `make lab:info`: `<project>`, `<runtime_service_account>`.

## IAM-1

- **Title:** Portal robot is project Owner
- **Status when broken:** FAIL
- **Plain language:** The portal's robot is the Owner of the whole project. If anyone ever tricks the portal into running their commands, they could delete every resource, read every secret, or run up a big bill. The portal already has the narrow permissions it needs, so Owner adds risk and nothing else.
- **Analogy:** You hired a delivery driver and gave them the master key to the whole building instead of the key to the mailroom.

**Check (read-only):**

```sh
gcloud projects get-iam-policy <project> --flatten="bindings[].members" --filter="bindings.members=serviceAccount:<runtime_service_account> AND (bindings.role=roles/owner OR bindings.role=roles/editor OR bindings.role=roles/viewer)" --format="value(bindings.role)"
```

- **Pass condition:** the command prints nothing.
- **Evidence to quote when it fails:** `roles/owner`

**Live fix:**

```sh
gcloud projects remove-iam-policy-binding <project> --member=serviceAccount:<runtime_service_account> --role=roles/owner --format=none
```

After the fix, open the portal, sign in as `ayu` (the password is in `make lab:passwords`), and upload or download a file. It still works, which proves Owner was never needed.

**Terraform change:** in `terraform/iam.tf`, delete the whole block that follows `# lab-misconfig: IAM-1`, including the marker line:

```hcl
# lab-misconfig: IAM-1
resource "google_project_iam_member" "app_owner" {
  project = var.project_id
  role    = "roles/owner"
  member  = google_service_account.app.member
}
```

**Talking point:** this is "least privilege": give each robot only what its job needs. The narrow permissions live in `storage.tf` and `secrets.tf`, next to the resources they cover.

## IAM-2

- **Title:** Long-lived robot key
- **Status when broken:** FAIL
- **Plain language:** A downloadable key for the robot exists and never expires, notice the year 9999. Anyone who gets the key file can act as the portal's robot from anywhere, forever. The portal does not even use it: on Cloud Run, the robot signs in automatically without any key.
- **Analogy:** A spare key to the building, cut years ago, that nobody remembers handing out, and that never stops working.

**Check (read-only):**

```sh
gcloud iam service-accounts keys list --iam-account=<runtime_service_account> --project=<project> --managed-by=user --format="value(name.basename(),validBeforeTime)"
```

- **Pass condition:** the command prints nothing.
- **Evidence to quote when it fails:** one line with the key ID and an expiry in the year `9999`.

**Live fix:** use the key ID from the check output.

```sh
gcloud iam service-accounts keys delete <key_id> --iam-account=<runtime_service_account> --project=<project> --quiet
```

**Terraform change:** in `terraform/iam.tf`, delete the whole block that follows `# lab-misconfig: IAM-2`, including the marker line:

```hcl
# lab-misconfig: IAM-2
resource "google_service_account_key" "app" {
  service_account_id = google_service_account.app.name
}
```

**Talking point:** Terraform kept a copy of this private key in its state file on your laptop. State files are secrets too: never commit them or share them. When nothing creates keys, nothing can leak them.
