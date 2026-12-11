# IAM: the portal's robot (service account). Its narrow permissions are next
# to the resources they cover: storage.tf and secrets.tf.

resource "google_service_account" "app" {
  account_id   = local.names.runtime_account
  display_name = "HimaDocs portal (runtime)"
  description  = "Identity the portal runs as on Cloud Run."

  depends_on = [time_sleep.apis_ready]
}

# lab-misconfig: IAM-1
resource "google_project_iam_member" "app_owner" {
  project = var.project_id
  role    = "roles/owner"
  member  = google_service_account.app.member
}

# lab-misconfig: IAM-2
resource "google_service_account_key" "app" {
  service_account_id = google_service_account.app.name
}
