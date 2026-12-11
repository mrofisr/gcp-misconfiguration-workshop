# Secret Manager

**Why the portal uses it:** the portal signs every login cookie with a secret key, so nobody can fake being `ayu`. The key lives in Secret Manager (a vault), and Cloud Run hands it to the portal when it starts. The key is not in the code or in the container image.

Values below come from `make lab:info`: `<project>`, `<secret_name>`.

## SM-1

- **Title:** Secret readable by any Google account
- **Status when broken:** FAIL
- **Plain language:** Anyone with any Google account, even a brand-new free Gmail, can read the session key. With the key, they can make their own login cookie and sign in to the portal as anyone. Only the portal's robot should be able to read it.
- **Analogy:** The vault is in place, but its combination is printed on a sign that every passer-by with a library card may read.

**Check (read-only):**

```sh
gcloud secrets get-iam-policy <secret_name> --project=<project> --flatten="bindings[].members" --filter="bindings.members=allUsers OR bindings.members=allAuthenticatedUsers" --format="value(bindings.role,bindings.members)"
```

- **Pass condition:** the command prints nothing.
- **Evidence to quote when it fails:** `roles/secretmanager.secretAccessor	allAuthenticatedUsers`

To see who should keep access (read-only):

```sh
gcloud secrets get-iam-policy <secret_name> --project=<project> --flatten="bindings[].members" --format="value(bindings.role,bindings.members)"
```

**Live fix:**

```sh
gcloud secrets remove-iam-policy-binding <secret_name> --project=<project> --member=allAuthenticatedUsers --role=roles/secretmanager.secretAccessor --format=none
```

**Terraform change:** in `terraform/secrets.tf`, delete the whole block that follows `# lab-misconfig: SM-1`, including the marker line:

```hcl
# lab-misconfig: SM-1
resource "google_secret_manager_secret_iam_member" "any_google_account" {
  secret_id = google_secret_manager_secret.session_key.id
  role      = "roles/secretmanager.secretAccessor"
  member    = "allAuthenticatedUsers"
}
```

**Talking point:** `allAuthenticatedUsers` sounds safe ("only signed-in people"), but it means every Google account in the world, not "people in my team". Treat it like `allUsers`.
