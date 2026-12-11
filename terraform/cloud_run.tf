# Cloud Run resources. The service is created by Terraform; make app:deploy
# replaces the bootstrap image with the app source built by Cloud Build.

resource "google_cloud_run_v2_service" "service" {
  name                = var.service_name
  location            = var.region
  deletion_protection = false

  template {
    service_account = google_service_account.lab.email

    scaling {
      min_instance_count = 0
      max_instance_count = 1
    }

    containers {
      # Bootstrap image. The source deploy replaces it; lifecycle ignores the
      # image so a later plan does not revert the deployed app.
      image = "us-docker.pkg.dev/cloudrun/container/hello"

      ports {
        container_port = 8080
      }

      env {
        name  = "BUCKET_NAME"
        value = var.bucket_name
      }

      env {
        name  = "SERVICE_ACCOUNT_EMAIL"
        value = google_service_account.lab.email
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
    # The source deploy replaces the bootstrap image with the built app and
    # stamps client/client_version/build_config on the service. gcloud also
    # writes min_instance_count explicitly. Ignore those so a later plan is
    # clean and never reverts the deployed app.
    ignore_changes = [
      client,
      client_version,
      build_config,
      scaling,
      template[0].containers[0].image,
      template[0].scaling,
    ]
  }
}

# The portal is public so participants can open it in a browser. The lab
# teaches the app-level authorization fix; this invoker is intentional.
resource "google_cloud_run_v2_service_iam_member" "public_invoker" {
  project  = var.project_id
  location = var.region
  name     = google_cloud_run_v2_service.service.name
  role     = "roles/run.invoker"
  member   = "allUsers"
}
