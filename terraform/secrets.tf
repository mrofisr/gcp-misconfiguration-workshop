# Secret Manager: the key the portal uses to sign session cookies.

# Generated during apply and written straight to Secret Manager. Ephemeral and
# write-only values never land in Terraform state.
ephemeral "random_password" "session_key" {
  length  = 48
  special = false
}

resource "google_secret_manager_secret" "session_key" {
  secret_id = local.names.secret

  replication {
    auto {}
  }

  depends_on = [time_sleep.apis_ready]
}

resource "google_secret_manager_secret_version" "session_key" {
  secret                 = google_secret_manager_secret.session_key.id
  secret_data_wo         = ephemeral.random_password.session_key.result
  secret_data_wo_version = 1
}

# The portal's robot may read this one secret.
resource "google_secret_manager_secret_iam_member" "app_accessor" {
  secret_id = google_secret_manager_secret.session_key.id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.app.member
}

# lab-misconfig: SM-1
resource "google_secret_manager_secret_iam_member" "any_google_account" {
  secret_id = google_secret_manager_secret.session_key.id
  role      = "roles/secretmanager.secretAccessor"
  member    = "allAuthenticatedUsers"
}
