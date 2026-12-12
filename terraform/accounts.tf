# Secret Manager: the portal's sign-in accounts.

locals {
  portal_accounts = {
    ayu  = "editor"
    bima = "viewer"
  }
}

# One random password per account, generated once per lab. Unlike the session
# key these are kept in Terraform state, so `make lab:passwords` can print them
# later. State is local and gitignored; treat it like a password file.
resource "random_password" "portal" {
  for_each = local.portal_accounts

  length  = 24
  special = false
}

resource "google_secret_manager_secret" "accounts" {
  secret_id = local.names.accounts_secret

  replication {
    auto {}
  }

  depends_on = [time_sleep.apis_ready]
}

# Only bcrypt hashes reach Secret Manager. bcrypt() salts randomly, so its
# result changes on every run; a write-only argument is never compared, which
# keeps `terraform plan` clean. To rotate, replace a random_password and raise
# secret_data_wo_version.
resource "google_secret_manager_secret_version" "accounts" {
  secret = google_secret_manager_secret.accounts.id
  secret_data_wo = jsonencode({
    accounts = [
      for username, role in local.portal_accounts : {
        username = username
        role     = role
        hash     = bcrypt(random_password.portal[username].result, 10)
      }
    ]
  })
  secret_data_wo_version = 1
}

# The portal's robot may read the accounts, and nobody else.
resource "google_secret_manager_secret_iam_member" "accounts_app_accessor" {
  secret_id = google_secret_manager_secret.accounts.id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.app.member
}
