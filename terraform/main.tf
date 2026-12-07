# INTENTIONALLY VULNERABLE — do not use this configuration outside the lab.

provider "google" {
  project = var.project_id
  region  = var.region
}

locals {
  bucket_name        = "${var.prefix}-files"
  service_name       = "${var.prefix}-files"
  service_account_id = "${var.prefix}-sa"
}

# Service resources live in gcs.tf, iam.tf, and cloud_run.tf.
# This file owns the provider and the shared names only.
