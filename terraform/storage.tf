# Cloud Storage: the bucket that holds the portal's documents.

resource "google_storage_bucket" "docs" {
  name                        = local.names.docs_bucket
  location                    = upper(var.region)
  force_destroy               = true
  uniform_bucket_level_access = true

  # lab-misconfig: GCS-2
  public_access_prevention = "inherited"

  depends_on = [time_sleep.apis_ready]
}

# The portal's robot may read, write, and delete documents in this bucket only.
resource "google_storage_bucket_iam_member" "app_objects" {
  bucket = google_storage_bucket.docs.name
  role   = "roles/storage.objectUser"
  member = google_service_account.app.member
}

# lab-misconfig: GCS-1
resource "google_storage_bucket_iam_member" "public_read" {
  bucket = google_storage_bucket.docs.name
  role   = "roles/storage.objectViewer"
  member = "allUsers"
}
