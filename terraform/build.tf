# Cloud Build: builds the portal image from app/ inside your project, as its
# own robot, so the lab never depends on Google's default service accounts.

resource "google_service_account" "build" {
  account_id   = local.names.build_account
  display_name = "HimaDocs image builder"
  description  = "Identity Cloud Build runs as when building the portal image."

  depends_on = [time_sleep.apis_ready]
}

# The source archive is uploaded here before each build. Terraform owns the
# bucket, so `make lab:destroy` removes it too.
resource "google_storage_bucket" "build" {
  name                        = local.names.build_bucket
  location                    = upper(var.region)
  force_destroy               = true
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"

  lifecycle_rule {
    condition {
      age = 1
    }
    action {
      type = "Delete"
    }
  }

  depends_on = [time_sleep.apis_ready]
}

resource "google_storage_bucket_iam_member" "build_staging" {
  bucket = google_storage_bucket.build.name
  role   = "roles/storage.objectUser"
  member = google_service_account.build.member
}

resource "google_artifact_registry_repository_iam_member" "build_push" {
  location   = google_artifact_registry_repository.app.location
  repository = google_artifact_registry_repository.app.name
  role       = "roles/artifactregistry.writer"
  member     = google_service_account.build.member
}

resource "google_project_iam_member" "build_logs" {
  project = var.project_id
  role    = "roles/logging.logWriter"
  member  = google_service_account.build.member
}
