output "project_id" {
  description = "Your workshop project."
  value       = var.project_id
}

output "region" {
  description = "Region of the lab resources."
  value       = var.region
}

output "service_name" {
  description = "Cloud Run service that runs the portal."
  value       = google_cloud_run_v2_service.portal.name
}

output "service_url" {
  description = "Portal URL."
  value       = google_cloud_run_v2_service.portal.uri
}

output "docs_bucket" {
  description = "Bucket that holds the portal's documents."
  value       = google_storage_bucket.docs.name
}

output "build_bucket" {
  description = "Bucket that stages image builds."
  value       = google_storage_bucket.build.name
}

output "runtime_service_account" {
  description = "Robot the portal runs as."
  value       = google_service_account.app.email
}

output "build_service_account" {
  description = "Robot that builds the portal image."
  value       = google_service_account.build.email
}

output "secret_name" {
  description = "Secret that holds the session key."
  value       = google_secret_manager_secret.session_key.secret_id
}

output "repository" {
  description = "Artifact Registry repository for the portal image."
  value       = google_artifact_registry_repository.app.repository_id
}

output "image" {
  description = "Image path the portal is deployed from."
  value       = local.image
}
