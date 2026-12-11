# INTENTIONALLY MISCONFIGURED LAB - apply only to your own workshop project.

provider "google" {
  project = var.project_id
  region  = var.region

  # Every resource that supports labels gets these, so the lab's resources are
  # easy to find (and to confirm gone) in the console.
  default_labels = local.labels
}
