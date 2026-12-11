# INTENTIONALLY VULNERABLE — do not use this configuration outside the lab.

provider "google" {
  project = var.project_id
  region  = var.region
}

# Resource names are set in terraform.tfvars (see terraform.tfvars.example).
# Service resources live in gcs.tf, iam.tf, and cloud_run.tf.
