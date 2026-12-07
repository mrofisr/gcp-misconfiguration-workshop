#!/usr/bin/env bash
# Removes every resource created by 'apply'. Safe to run twice.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

require_lab_project
confirm_project "delete" "deletes the Terraform-managed Cloud Run service and all lab resources in the lab project"

terraform -chdir="$TERRAFORM_DIR" init -input=false

if terraform_state_exists; then
  output="$(terraform_output bucket_name)"
  if [ -n "$output" ]; then BUCKET_NAME="$output"; fi
  output="$(terraform_output service_name)"
  if [ -n "$output" ]; then SERVICE_NAME="$output"; fi
fi

log_info "destroy: removing Terraform-managed resources for prefix $PREFIX"
terraform -chdir="$TERRAFORM_DIR" destroy -auto-approve -input=false

LEFTOVERS=0
if gcloud storage buckets describe "gs://$BUCKET_NAME" --project="$PROJECT_ID" >/dev/null 2>&1; then
  log_warn "bucket gs://$BUCKET_NAME still exists; it may be outside Terraform state"
  LEFTOVERS=1
fi
if gcloud run services describe "$SERVICE_NAME" --region="$REGION" --project="$PROJECT_ID" >/dev/null 2>&1; then
  log_warn "Cloud Run service $SERVICE_NAME still exists; it may be outside Terraform state"
  LEFTOVERS=1
fi

if [ "$LEFTOVERS" -eq 0 ]; then
  log_ok "destroy complete: bucket gs://$BUCKET_NAME and service $SERVICE_NAME are absent"
else
  log_warn "destroy finished with a leftover resource; inspect the reports above and remove it in the lab project"
  exit 1
fi
