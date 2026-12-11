variable "project_id" {
  type        = string
  description = "Lab project ID provided by the organizer."
}

variable "bucket_name" {
  type        = string
  description = "Globally unique name for the lab Cloud Storage bucket."
}

variable "service_name" {
  type        = string
  description = "Name for the lab Cloud Run service."
}

variable "service_account_id" {
  type        = string
  description = "Account ID for the lab service account."
}

variable "region" {
  type        = string
  default     = "us-central1"
  description = "Region for the lab resources."
}

variable "memory" {
  type        = string
  default     = "256Mi"
  description = "Memory limit for the Cloud Run service, for example 256Mi, 512Mi, or 1Gi."

  validation {
    condition     = can(regex("^[0-9]+(Mi|Gi)$", var.memory))
    error_message = "The memory value must be a Cloud Run memory limit such as 256Mi, 512Mi, or 1Gi."
  }
}
