variable "project_id" {
  type        = string
  description = "Lab project ID provided by the organizer."
}

variable "prefix" {
  type        = string
  default     = "gdg-semarang-lab"
  description = "Unique prefix for bucket, service account, and service names."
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
