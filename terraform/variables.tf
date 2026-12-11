variable "project_id" {
  type        = string
  description = "Your own workshop project ID (the project you created for the lab)."

  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{4,28}[a-z0-9]$", var.project_id))
    error_message = "project_id must be a Google Cloud project ID: 6-30 characters, lowercase letters, digits, and hyphens, starting with a letter."
  }
}

variable "region" {
  type        = string
  default     = "us-central1"
  description = "Region for the lab. us-central1 keeps every service in the free tier."

  validation {
    condition     = contains(["us-central1", "us-east1", "us-west1", "europe-west1", "asia-southeast1", "asia-southeast2"], var.region)
    error_message = "region must be one of us-central1, us-east1, us-west1, europe-west1, asia-southeast1, or asia-southeast2."
  }
}

variable "memory" {
  type        = string
  default     = "256Mi"
  description = "Memory for the portal container: 128Mi, 256Mi, or 512Mi."

  validation {
    condition     = contains(["128Mi", "256Mi", "512Mi"], var.memory)
    error_message = "memory must be 128Mi, 256Mi, or 512Mi."
  }
}
