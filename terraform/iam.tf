# Identity and access resources. INTENTIONALLY VULNERABLE for the lab.

# VULNERABILITY 2: anyone on the internet can read the bucket.
# FIX: delete this resource.
resource "google_storage_bucket_iam_member" "public_viewer" {
  bucket = local.bucket_name
  role   = "roles/storage.objectViewer"
  member = "allUsers"

  depends_on = [google_storage_bucket.lab]
}

# VULNERABILITY 3: the app's robot user has far more access than it needs.
# FIX: delete the project-level owner binding and add a bucket-scoped
# roles/storage.objectAdmin binding for this service account instead.
resource "google_service_account" "lab" {
  account_id   = local.service_account_id
  display_name = "Lab app service account (intentionally over-permissive)"
}

resource "google_project_iam_member" "lab_owner" {
  project = var.project_id
  role    = "roles/owner"
  member  = "serviceAccount:${google_service_account.lab.email}"
}

# VULNERABILITY 4: a downloadable long-lived key for the robot user.
# FIX: delete this resource, app/keys/lab-key.json, the Dockerfile COPY line,
# and the hardcoded key path in app/internal/storage/client.go.
resource "google_service_account_key" "lab_key" {
  service_account_id = google_service_account.lab.name
}
