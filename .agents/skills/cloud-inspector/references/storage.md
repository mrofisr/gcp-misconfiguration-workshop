# Cloud Storage

**Why the portal uses it:** every document you upload is saved as an object in the documents bucket (a storage folder in the cloud).

Values below come from `make lab:info`: `<project>`, `<docs_bucket>`.

## GCS-1

- **Title:** Public documents bucket
- **Status when broken:** FAIL
- **Plain language:** Anyone on the internet, without signing in, can download every file in the bucket, including the member list with phone numbers. The portal's sign-in does not matter: the files are reachable directly from Cloud Storage.
- **Analogy:** You locked the front door of the office (the portal sign-in), but the filing cabinet is standing on the sidewalk.

**Check (read-only):**

```sh
gcloud storage buckets get-iam-policy gs://<docs_bucket> --project=<project> --flatten="bindings[].members" --format="value(bindings.role,bindings.members)"
```

- **Pass condition:** no line ends with `allUsers` or `allAuthenticatedUsers`. (This command does not support `--filter`, so it prints every binding; the other lines, such as `projectOwner:` or the portal robot, are expected.)
- **Evidence to quote when it fails:** `roles/storage.objectViewer	allUsers`

**Attacker view:** `make attack:bucket` prints `EXPOSED` and the first lines of `anggota-2026.csv` before the fix, and `BLOCKED` after it.

**Live fix:**

```sh
gcloud storage buckets remove-iam-policy-binding gs://<docs_bucket> --project=<project> --member=allUsers --role=roles/storage.objectViewer --format=none
```

**Terraform change:** in `terraform/storage.tf`, delete the whole block that follows `# lab-misconfig: GCS-1`, including the marker line:

```hcl
# lab-misconfig: GCS-1
resource "google_storage_bucket_iam_member" "public_read" {
  bucket = google_storage_bucket.docs.name
  role   = "roles/storage.objectViewer"
  member = "allUsers"
}
```

**Talking point:** `allUsers` means "everyone on the internet". A bucket should almost never need it. If you really publish a website from a bucket, use a separate bucket for it, never the one with private documents.

## GCS-2

- **Title:** Public access prevention not enforced
- **Status when broken:** FAIL
- **Plain language:** Nothing stops anyone on the team from making this bucket public again with one command. "Public access prevention" is a safety lock: when it is enforced, Google refuses every public permission on the bucket.
- **Analogy:** Removing the cabinet from the sidewalk is good. Bolting it to the office floor so nobody can carry it outside again is better.

**Check (read-only):**

```sh
gcloud storage buckets describe gs://<docs_bucket> --project=<project> --format="value(public_access_prevention)"
```

- **Pass condition:** the command prints `enforced`.
- **Evidence to quote when it fails:** `inherited`

**Live fix:**

```sh
gcloud storage buckets update gs://<docs_bucket> --project=<project> --public-access-prevention
```

**Terraform change:** in `terraform/storage.tf`, on the line after `# lab-misconfig: GCS-2`, change the value from `"inherited"` to `"enforced"`. Keep the marker comment.

```hcl
  # lab-misconfig: GCS-2
  public_access_prevention = "enforced"
```

**Talking point:** GCS-1 fixes today's problem, and GCS-2 prevents tomorrow's. Good security has a fix and a guardrail.
