# Single entry point for the lab. All workflow logic lives here; there are no
# helper scripts. Run targets from the repository root.
#
# Examples: make check:doctor, make terraform:plan, make app:dev
# Add ARGS=--yes to skip the typing prompt on changing targets.

SHELL := /bin/bash
.SHELLFLAGS := -euo pipefail -c
.ONESHELL:
.DEFAULT_GOAL := help

TF_DIR := terraform
APP_DIR := app
TFVARS := $(TF_DIR)/terraform.tfvars

# Terraform reads terraform.tfvars itself; read the same values here so checks
# and gcloud commands use identical settings.
tf_var = $(shell grep -m1 -E '^[[:space:]]*$(1)[[:space:]]*=' $(TFVARS) 2>/dev/null | sed -E 's/^[^=]*=[[:space:]]*"?([^"]*)"?.*/\1/')
PROJECT_ID := $(call tf_var,project_id)
REGION := $(or $(call tf_var,region),us-central1)
MEMORY := $(or $(call tf_var,memory),256Mi)
BUCKET_NAME := $(call tf_var,bucket_name)
SERVICE_NAME := $(call tf_var,service_name)
SERVICE_ACCOUNT_ID := $(call tf_var,service_account_id)
SERVICE_ACCOUNT_EMAIL := $(SERVICE_ACCOUNT_ID)@$(PROJECT_ID).iam.gserviceaccount.com

ARGS ?=
ASSUME_YES := $(findstring --yes,$(ARGS))

define common_helpers
  FAILURES=0
  log_info() { printf 'INFO  %s\n' "$$*"; }
  log_ok() { printf 'PASS  %s\n' "$$*"; }
  log_warn() { printf 'WARN  %s\n' "$$*"; }
  log_fail() { printf 'FAIL  %s\n' "$$*" >&2; FAILURES=$$((FAILURES + 1)); }
  have_cmd() { command -v "$$1" >/dev/null 2>&1; }
  check_cmd() {
    if have_cmd "$$1"; then log_ok "$$1 is installed"; else log_fail "$$1 is missing; install it and re-run make check:doctor"; fi
  }
endef

define require_config
  if [ ! -f '$(TFVARS)' ]; then
    log_fail "Lab config is missing. Copy $(TF_DIR)/terraform.tfvars.example to $(TFVARS) and set your lab values, then re-run."
    exit 1
  fi
  if [ -z '$(PROJECT_ID)' ]; then
    log_fail "project_id is empty in $(TFVARS). Set it to your lab project, then re-run."
    exit 1
  fi
  if [ -z '$(BUCKET_NAME)' ] || [ -z '$(SERVICE_NAME)' ]; then
    log_fail "bucket_name and service_name must be set in $(TFVARS)."
    exit 1
  fi
endef

define require_lab
  $(require_config)
  if ! have_cmd gcloud; then
    log_fail "gcloud is not installed. Install it: https://cloud.google.com/sdk/docs/install"
    exit 1
  fi
  account="$$(gcloud auth list --filter=status:ACTIVE --format='value(account)' 2>/dev/null | head -n1 || true)"
  if [ -z "$$account" ]; then
    log_fail "Not logged in. Run: gcloud auth login"
    exit 1
  fi
  active="$$(gcloud config get-value project 2>/dev/null || true)"
  if [ "$$active" != '$(PROJECT_ID)' ]; then
    log_fail "gcloud is using '$$active' but the lab project is '$(PROJECT_ID)'. Run: gcloud config set project $(PROJECT_ID)"
    exit 1
  fi
  log_ok "Lab project confirmed: $(PROJECT_ID)"
endef

define confirm_change
  printf 'About to %s in lab project %s (region %s, bucket %s, service %s).\n' "$$ACTION" '$(PROJECT_ID)' '$(REGION)' '$(BUCKET_NAME)' '$(SERVICE_NAME)'
  printf 'Effect: %s\n' "$$EFFECT"
  printf 'Cost note: uses the organizer-provided lab project; Cloud Run scales to zero and is removed at teardown.\n'
  if [ -n '$(ASSUME_YES)' ]; then
    log_warn "ARGS=--yes: typing prompt skipped; the lab project check still applied"
  else
    answer=""
    printf 'Type the lab project ID to continue: '
    if ! read -r answer; then answer=""; fi
    if [ "$$answer" != '$(PROJECT_ID)' ]; then
      log_info "Cancelled. Nothing was changed."
      exit 1
    fi
  fi
endef

.PHONY: help check\:doctor check\:local terraform\:init terraform\:fmt terraform\:validate \
	terraform\:plan terraform\:apply terraform\:destroy terraform\:outputs \
	app\:dev app\:fmt app\:test app\:build app\:deploy lab\:apply lab\:destroy

help:
	@cat <<'EOF'
	Lab commands (run from the repository root):

	  make check:doctor        Read-only check of tools, files, sign-in, and resources
	  make check:local         Format/validate checks that need no Google Cloud access

	  make terraform:init      Initialise the Terraform working directory
	  make terraform:fmt       Check Terraform formatting
	  make terraform:validate  Validate the Terraform configuration
	  make terraform:plan      Preview the vulnerable infrastructure (no changes)
	  make terraform:apply     Create the infrastructure only
	  make terraform:destroy   Remove the infrastructure
	  make terraform:outputs   Show the Terraform outputs

	  make app:dev             Run the portal locally (needs Application Default Credentials)
	  make app:fmt             Check Go formatting
	  make app:test            Vet and test the Go app
	  make app:build           Build the Go app
	  make app:deploy          Deploy the portal source to the Cloud Run service

	  make lab:apply           Create the infrastructure and deploy the app (one prompt)
	  make lab:destroy         Remove the whole lab (one prompt)

	Add ARGS=--yes to skip the typing prompt on apply/deploy/destroy targets.
	The lab project check still runs, and a wrong project always stops the command.
	EOF

check\:doctor:
	@$(common_helpers)
	log_info "check:doctor: checking local tools"
	check_cmd gcloud
	check_cmd terraform
	check_cmd go
	check_cmd make
	if have_cmd agy; then log_ok "Antigravity CLI is installed"; else log_warn "agy is missing; install it in the first 10 minutes"; fi

	log_info "check:doctor: checking the lab layout"
	missing=0
	for file in main.tf versions.tf variables.tf outputs.tf gcs.tf iam.tf cloud_run.tf; do
	  if [ ! -f "$(TF_DIR)/$$file" ]; then log_fail "terraform/$$file is missing"; missing=1; fi
	done
	if [ -d "$(TF_DIR)/modules" ]; then log_fail "terraform/modules/ exists; the lab uses one flat root module"; missing=1; fi
	if [ "$$missing" -eq 0 ]; then log_ok "flat Terraform service files are present"; fi

	if [ -f '$(TFVARS)' ]; then log_ok "$(TFVARS) is present"; else log_fail "$(TFVARS) is missing; copy $(TF_DIR)/terraform.tfvars.example and set project_id, region, memory, and the resource names"; fi

	missing=0
	for path in app/cmd/main.go app/internal/portal/portal.go app/internal/security/security.go app/internal/storage/client.go app/keys/lab-key.json; do
	  if [ ! -f "$$path" ]; then log_fail "$$path is missing"; missing=1; fi
	done
	if [ "$$missing" -eq 0 ]; then log_ok "portal cmd/internal layout is present"; fi

	log_info "check:doctor: checking Google Cloud access"
	if [ -n '$(PROJECT_ID)' ]; then log_ok "Lab project is set to $(PROJECT_ID)"; else log_fail "Lab project is empty; set project_id in $(TFVARS)"; fi
	if have_cmd gcloud; then
	  account="$$(gcloud auth list --filter=status:ACTIVE --format='value(account)' 2>/dev/null | head -n1 || true)"
	  if [ -n "$$account" ]; then log_ok "gcloud is signed in as $$account"; else log_fail "Not logged in. Run: gcloud auth login"; fi
	  if gcloud auth application-default print-access-token >/dev/null 2>&1; then log_ok "Application Default Credentials are available"; else log_fail "ADC is missing; run: gcloud auth application-default login"; fi
	  if [ -n '$(PROJECT_ID)' ]; then
	    enabled="$$(gcloud beta billing projects describe '$(PROJECT_ID)' --format='value(billingEnabled)' 2>/dev/null || true)"
	    if [ "$$enabled" = "True" ]; then log_ok "lab project $(PROJECT_ID) has billing enabled"; else log_fail "lab project $(PROJECT_ID) has no billing enabled (or billing info is unavailable); check the organizer's sheet"; fi
	    if [ -z '$(BUCKET_NAME)' ]; then
	      log_warn "bucket name is not configured; set bucket_name in $(TFVARS)"
	    elif gcloud storage buckets describe "gs://$(BUCKET_NAME)" --project='$(PROJECT_ID)' >/dev/null 2>&1; then log_ok "bucket gs://$(BUCKET_NAME) exists"; else log_warn "bucket gs://$(BUCKET_NAME) not found yet (run 'make lab:apply' to create it)"; fi
	    if [ -z '$(SERVICE_NAME)' ]; then
	      log_warn "service name is not configured; set service_name in $(TFVARS)"
	    elif gcloud run services describe '$(SERVICE_NAME)' --region='$(REGION)' --project='$(PROJECT_ID)' >/dev/null 2>&1; then log_ok "Cloud Run service $(SERVICE_NAME) exists"; else log_warn "Cloud Run service $(SERVICE_NAME) not found yet (run 'make lab:apply' to create it)"; fi
	  fi
	fi

	log_info "check:doctor: checking Antigravity MCP configuration"
	config="$$HOME/.gemini/config/mcp_config.json"
	if [ -f "$$config" ] && grep -q 'geminicloudassist.googleapis.com/mcp' "$$config"; then log_ok "Antigravity MCP config contains the Gemini Cloud Assist server"; else log_warn "Antigravity MCP config not found; copy .agents/mcp_config.json to ~/.gemini/config/"; fi

	if [ "$$FAILURES" -eq 0 ]; then log_ok "all checks passed"; else log_fail "$$FAILURES check(s) failed"; exit 1; fi

check\:local:
	@$(common_helpers)
	log_info "check:local: Terraform formatting and validation"
	terraform -chdir=$(TF_DIR) fmt -check
	terraform -chdir=$(TF_DIR) init -backend=false -input=false >/dev/null
	terraform -chdir=$(TF_DIR) validate
	log_info "check:local: Go formatting, vet, test, and build"
	cd $(APP_DIR) && gofmt -l . && go vet ./... && go test ./... && go build ./...
	log_ok "local checks passed"

terraform\:init:
	@terraform -chdir=$(TF_DIR) init -input=false

terraform\:fmt:
	@terraform -chdir=$(TF_DIR) fmt -check

terraform\:validate:
	@terraform -chdir=$(TF_DIR) init -backend=false -input=false >/dev/null
	@terraform -chdir=$(TF_DIR) validate

terraform\:outputs:
	@terraform -chdir=$(TF_DIR) output

terraform\:plan:
	@$(common_helpers)
	$(require_config)
	log_info "terraform:plan: previewing changes in lab project $(PROJECT_ID) (no changes made)"
	terraform -chdir=$(TF_DIR) init -input=false >/dev/null
	terraform -chdir=$(TF_DIR) plan -input=false -no-color

terraform\:apply:
	@$(common_helpers)
	$(require_lab)
	ACTION='create' EFFECT='creates a public bucket, a broad permission, a key, and the Terraform-managed Cloud Run service'
	$(confirm_change)
	log_info "terraform:apply: project=$(PROJECT_ID) region=$(REGION) bucket=$(BUCKET_NAME) service=$(SERVICE_NAME) memory=$(MEMORY)"
	terraform -chdir=$(TF_DIR) init -input=false
	if ! terraform -chdir=$(TF_DIR) state list 2>/dev/null | grep -qx 'google_cloud_run_v2_service.service' && gcloud run services describe '$(SERVICE_NAME)' --region='$(REGION)' --project='$(PROJECT_ID)' >/dev/null 2>&1; then
	  log_info "terraform:apply: importing existing Cloud Run service $(SERVICE_NAME) into state"
	  if ! terraform -chdir=$(TF_DIR) import -input=false google_cloud_run_v2_service.service "projects/$(PROJECT_ID)/locations/$(REGION)/services/$(SERVICE_NAME)"; then
	    log_fail "could not import Cloud Run service $(SERVICE_NAME)"
	    log_info "Fallback: remove the old-layout lab and apply cleanly."
	    exit 1
	  fi
	fi
	terraform -chdir=$(TF_DIR) apply -auto-approve -input=false
	out_bucket="$$(terraform -chdir=$(TF_DIR) output -raw bucket_name 2>/dev/null || true)"
	out_service="$$(terraform -chdir=$(TF_DIR) output -raw service_name 2>/dev/null || true)"
	out_url="$$(terraform -chdir=$(TF_DIR) output -raw service_url 2>/dev/null || true)"
	if [ -z "$$out_bucket" ] || [ -z "$$out_service" ]; then
	  log_fail "Terraform did not return the bucket and service outputs"
	  exit 1
	fi
	log_ok "terraform:apply complete: bucket gs://$$out_bucket and service $$out_service"
	if [ -n "$$out_url" ]; then log_ok "portal URL: $$out_url"; fi

terraform\:destroy:
	@$(common_helpers)
	$(require_lab)
	ACTION='delete' EFFECT='deletes the Terraform-managed Cloud Run service and all lab resources in the lab project'
	$(confirm_change)
	terraform -chdir=$(TF_DIR) init -input=false
	bucket='$(BUCKET_NAME)'
	service='$(SERVICE_NAME)'
	if [ -n "$$(terraform -chdir=$(TF_DIR) state list 2>/dev/null || true)" ]; then
	  output="$$(terraform -chdir=$(TF_DIR) output -raw bucket_name 2>/dev/null || true)"
	  if [ -n "$$output" ]; then bucket="$$output"; fi
	  output="$$(terraform -chdir=$(TF_DIR) output -raw service_name 2>/dev/null || true)"
	  if [ -n "$$output" ]; then service="$$output"; fi
	fi
	log_info "terraform:destroy: removing Terraform-managed resources in project $(PROJECT_ID)"
	terraform -chdir=$(TF_DIR) destroy -auto-approve -input=false
	leftovers=0
	if gcloud storage buckets describe "gs://$$bucket" --project='$(PROJECT_ID)' >/dev/null 2>&1; then
	  log_warn "bucket gs://$$bucket still exists; it may be outside Terraform state"
	  leftovers=1
	fi
	if gcloud run services describe "$$service" --region='$(REGION)' --project='$(PROJECT_ID)' >/dev/null 2>&1; then
	  log_warn "Cloud Run service $$service still exists; it may be outside Terraform state"
	  leftovers=1
	fi
	if [ "$$leftovers" -eq 0 ]; then
	  log_ok "destroy complete: bucket gs://$$bucket and service $$service are absent"
	else
	  log_warn "destroy finished with a leftover resource; inspect the reports above and remove it in the lab project"
	  exit 1
	fi

app\:dev:
	@$(common_helpers)
	$(require_config)
	log_info "app:dev: starting the portal locally; stop with Ctrl-C"
	cd $(APP_DIR) && BUCKET_NAME='$(BUCKET_NAME)' SERVICE_ACCOUNT_EMAIL='$(SERVICE_ACCOUNT_EMAIL)' GOOGLE_CLOUD_PROJECT='$(PROJECT_ID)' go run ./cmd

app\:fmt:
	@cd $(APP_DIR) && gofmt -l .

app\:test:
	@cd $(APP_DIR) && go vet ./... && go test ./...

app\:build:
	@cd $(APP_DIR) && go build ./...

app\:deploy:
	@$(common_helpers)
	$(require_lab)
	ACTION='deploy' EFFECT='deploys the portal source to the Terraform-managed Cloud Run service'
	$(confirm_change)
	terraform -chdir=$(TF_DIR) init -input=false >/dev/null
	out_bucket="$$(terraform -chdir=$(TF_DIR) output -raw bucket_name 2>/dev/null || true)"
	out_service="$$(terraform -chdir=$(TF_DIR) output -raw service_name 2>/dev/null || true)"
	out_sa="$$(terraform -chdir=$(TF_DIR) output -raw service_account_email 2>/dev/null || true)"
	if [ -z "$$out_bucket" ] || [ -z "$$out_service" ] || [ -z "$$out_sa" ]; then
	  log_fail "Terraform did not return the bucket, service, and service-account outputs"
	  exit 1
	fi
	log_info "app:deploy: deploying the portal source to $$out_service"
	gcloud run deploy "$$out_service" \
	  --source=$(APP_DIR) \
	  --project='$(PROJECT_ID)' \
	  --region='$(REGION)' \
	  --service-account="$$out_sa" \
	  --min=0 \
	  --max=1 \
	  --memory='$(MEMORY)' \
	  --set-env-vars="BUCKET_NAME=$$out_bucket,SERVICE_ACCOUNT_EMAIL=$$out_sa" \
	  --allow-unauthenticated \
	  --quiet
	log_ok "app:deploy complete: $$out_service"

lab\:apply:
	@$(common_helpers)
	$(require_lab)
	ACTION='create' EFFECT='creates the vulnerable lab resources and deploys the portal source'
	$(confirm_change)
	$(MAKE) terraform:apply ARGS=--yes
	$(MAKE) app:deploy ARGS=--yes
	log_ok "lab:apply complete"

lab\:destroy:
	@$(common_helpers)
	$(require_lab)
	ACTION='delete' EFFECT='deletes the whole lab, including the Cloud Run service'
	$(confirm_change)
	$(MAKE) terraform:destroy ARGS=--yes
	log_ok "lab:destroy complete"
