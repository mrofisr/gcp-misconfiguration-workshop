# Cloud Storage resources. INTENTIONALLY VULNERABLE for the lab.

resource "google_storage_bucket" "lab" {
  name                        = local.bucket_name
  location                    = upper(var.region)
  force_destroy               = true
  uniform_bucket_level_access = true

  # VULNERABILITY 1: public access prevention is not enforced.
  # FIX: change "inherited" to "enforced".
  public_access_prevention = "inherited"
}
