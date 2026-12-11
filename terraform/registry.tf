# Artifact Registry: where the portal's container image is stored.

resource "google_artifact_registry_repository" "app" {
  location      = var.region
  repository_id = local.names.repository
  format        = "DOCKER"
  description   = "Container images for the HimaDocs portal."

  depends_on = [time_sleep.apis_ready]
}

# lab-misconfig: AR-1
resource "google_artifact_registry_repository_iam_member" "public_pull" {
  location   = google_artifact_registry_repository.app.location
  repository = google_artifact_registry_repository.app.name
  role       = "roles/artifactregistry.reader"
  member     = "allUsers"
}
