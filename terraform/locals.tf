locals {
  # Every participant gets the same names; only the project ID differs. Bucket
  # names are global across Google Cloud, so they include the project ID.
  app_name = "doc-portal"

  names = {
    service         = local.app_name
    runtime_account = "${local.app_name}-app"
    build_account   = "${local.app_name}-build"
    secret          = "${local.app_name}-session-key"
    accounts_secret = "${local.app_name}-accounts"
    repository      = local.app_name
    docs_bucket     = "${var.project_id}-${local.app_name}-docs"
    build_bucket    = "${var.project_id}-${local.app_name}-build"
  }

  image = "${var.region}-docker.pkg.dev/${var.project_id}/${local.names.repository}/portal:lab"

  labels = {
    workshop   = "gcp-misconfig"
    managed-by = "terraform"
  }

  apis = [
    "artifactregistry.googleapis.com",
    "cloudbuild.googleapis.com",
    "cloudresourcemanager.googleapis.com",
    "iam.googleapis.com",
    "logging.googleapis.com",
    "run.googleapis.com",
    "secretmanager.googleapis.com",
    "storage.googleapis.com",
  ]
}
