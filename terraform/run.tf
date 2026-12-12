# Cloud Run: runs the portal. Terraform creates the service with a
# placeholder image; `make lab:apply` then builds the portal image and rolls
# it out. Terraform ignores the image afterwards, so later plans stay clean.

resource "google_cloud_run_v2_service" "portal" {
  name                = local.names.service
  location            = var.region
  deletion_protection = false
  ingress             = "INGRESS_TRAFFIC_ALL"

  template {
    service_account = google_service_account.app.email

    scaling {
      min_instance_count = 0
      max_instance_count = 1
    }

    containers {
      image = "us-docker.pkg.dev/cloudrun/container/hello"

      ports {
        container_port = 8080
      }

      env {
        name  = "BUCKET_NAME"
        value = google_storage_bucket.docs.name
      }

      # Cloud Run reads the key from Secret Manager when the container starts.
      env {
        name = "SESSION_KEY"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.session_key.secret_id
            version = "latest"
          }
        }
      }

      # Usernames, roles and bcrypt hashes; no plain passwords.
      env {
        name = "PORTAL_ACCOUNTS"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.accounts.secret_id
            version = "latest"
          }
        }
      }

      resources {
        limits = {
          cpu    = "1"
          memory = var.memory
        }
        cpu_idle = true
      }
    }
  }

  lifecycle {
    # The deploy replaces the placeholder image and stamps client fields.
    ignore_changes = [
      client,
      client_version,
      template[0].containers[0].image,
    ]
  }

  depends_on = [
    google_secret_manager_secret_version.session_key,
    google_secret_manager_secret_iam_member.app_accessor,
    google_secret_manager_secret_version.accounts,
    google_secret_manager_secret_iam_member.accounts_app_accessor,
  ]
}

# Public by design: the portal is a website, so anyone may open it. This is
# not a lab misconfiguration; the portal's own sign-in protects the documents.
resource "google_cloud_run_v2_service_iam_member" "public_invoker" {
  project  = var.project_id
  location = google_cloud_run_v2_service.portal.location
  name     = google_cloud_run_v2_service.portal.name
  role     = "roles/run.invoker"
  member   = "allUsers"
}
