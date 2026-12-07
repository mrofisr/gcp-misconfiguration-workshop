#!/usr/bin/env bash
# Creates the deliberately vulnerable lab resources and deploys the app.
set -euo pipefail
source "$(dirname "${BASH_SOURCE[0]}")/common.sh"

require_lab_project
confirm_project "create" "creates a public bucket, a broad permission, a key, and the Terraform-managed Cloud Run service, then deploys the portal source"

log_info "apply: project=$PROJECT_ID region=$REGION prefix=$PREFIX memory=$MEMORY"

terraform -chdir="$TERRAFORM_DIR" init -input=false

# Cloud Run used to be created by this script. Import an existing service
# before apply so an already-prepared lab is adopted instead of duplicated.
if ! terraform_state_has "google_cloud_run_v2_service.service" &&
  gcloud run services describe "$SERVICE_NAME" --region="$REGION" --project="$PROJECT_ID" >/dev/null 2>&1; then
  log_info "apply: importing existing Cloud Run service $SERVICE_NAME into Terraform state"
  if ! terraform -chdir="$TERRAFORM_DIR" import -input=false \
    google_cloud_run_v2_service.service \
    "projects/$PROJECT_ID/locations/$REGION/services/$SERVICE_NAME"; then
    log_fail "could not import Cloud Run service $SERVICE_NAME"
    log_info "Fallback: destroy the old-layout lab and apply cleanly."
    exit 1
  fi
fi

terraform -chdir="$TERRAFORM_DIR" apply -auto-approve -input=false

BUCKET_NAME="$(terraform_output bucket_name)"
SERVICE_NAME="$(terraform_output service_name)"
SERVICE_ACCOUNT_EMAIL="$(terraform_output service_account_email)"
if [ -z "$BUCKET_NAME" ] || [ -z "$SERVICE_NAME" ] || [ -z "$SERVICE_ACCOUNT_EMAIL" ]; then
  log_fail "Terraform did not return the bucket, service, and service-account outputs"
  exit 1
fi

log_info "apply: deploying the portal source to Terraform-managed service $SERVICE_NAME"
gcloud run deploy "$SERVICE_NAME" \
  --source="$APP_DIR" \
  --project="$PROJECT_ID" \
  --region="$REGION" \
  --service-account="$SERVICE_ACCOUNT_EMAIL" \
  --min=0 \
  --max=1 \
  --memory="$MEMORY" \
  --set-env-vars="BUCKET_NAME=$BUCKET_NAME,SERVICE_ACCOUNT_EMAIL=$SERVICE_ACCOUNT_EMAIL" \
  --allow-unauthenticated \
  --quiet

log_ok "apply complete: bucket gs://$BUCKET_NAME and service $SERVICE_NAME"
SERVICE_URL="$(terraform_output service_url)"
if [ -n "$SERVICE_URL" ]; then
  log_ok "portal URL: $SERVICE_URL"
fi
