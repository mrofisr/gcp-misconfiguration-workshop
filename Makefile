# Single entry point for the workshop. All workflow logic lives here. Run every
# target from the repository root. Every participant target also has a
# PowerShell twin in lab.ps1 (Windows without WSL): when you change a
# participant target here, change it there too. make check:local guards the
# target names and catalog IDs.
#
#   make                     list the commands
#   make check:doctor        am I ready?
#   make lab:apply           create my lab
#   make lab:score           how many misconfigurations have I fixed?
#
# Targets that change Google Cloud ask you to type your project ID first.
# Add ARGS=--yes to skip that prompt; the project check still runs.

SHELL := /bin/bash
.SHELLFLAGS := -euo pipefail -c
.ONESHELL:
.DEFAULT_GOAL := help

TF_DIR := terraform
APP_DIR := app
TFVARS := $(TF_DIR)/terraform.tfvars
TF := terraform -chdir=$(TF_DIR)
SKILL_DIR := .agents/skills/cloud-inspector
PATCH := $(SKILL_DIR)/references/terraform-fixes.patch
COMPOSE := docker compose -f docker-compose.dev.yaml
PORTAL_PORT ?= 8080
export PORTAL_PORT

# The six catalog findings, in teaching order. Keep in sync with the
# `lab-misconfig:` markers and the skill references (check:solution guards it).
CATALOG_IDS := GCS-1 GCS-2 IAM-1 IAM-2 SM-1 AR-1

# Terraform reads terraform.tfvars itself; read the same two values here.
tf_var = $(shell grep -m1 -E '^[[:space:]]*$(1)[[:space:]]*=' $(TFVARS) 2>/dev/null | sed -E 's/^[^=]*=[[:space:]]*"?([^"]*)"?.*/\1/')
PROJECT_ID := $(call tf_var,project_id)
REGION := $(or $(call tf_var,region),us-central1)

# Fixed lab names (same rule as terraform/locals.tf). Used only to look for
# leftovers after a destroy, when Terraform outputs no longer exist.
APP_NAME := doc-portal

ARGS ?=
ASSUME_YES := $(findstring --yes,$(ARGS))
ID ?=

define common_helpers
  FAILURES=0
  log_info() { printf 'INFO  %s\n' "$$*"; }
  log_ok() { printf 'PASS  %s\n' "$$*"; }
  log_warn() { printf 'WARN  %s\n' "$$*"; }
  log_fail() { printf 'FAIL  %s\n' "$$*" >&2; FAILURES=$$((FAILURES + 1)); }
  have_cmd() { command -v "$$1" >/dev/null 2>&1; }
  tf_out() { $(TF) output -raw "$$1" 2>/dev/null || true; }
endef

define require_config
  if [ ! -f '$(TFVARS)' ]; then
    log_fail "Lab settings are missing. Copy $(TF_DIR)/terraform.tfvars.example to $(TFVARS) and set project_id."
    exit 1
  fi
  if [ -z '$(PROJECT_ID)' ] || [ '$(PROJECT_ID)' = 'your-workshop-project-id' ]; then
    log_fail "project_id is not set in $(TFVARS). Set it to your workshop project ID."
    exit 1
  fi
endef

# Signed in, and gcloud points at the lab project. Never prompts.
define require_lab
  $(require_config)
  if ! have_cmd gcloud; then
    log_fail "gcloud is not installed. Install it: https://cloud.google.com/sdk/docs/install"
    exit 1
  fi
  account="$$(gcloud auth list --filter=status:ACTIVE --format='value(account)' </dev/null 2>/dev/null | head -n1 || true)"
  if [ -z "$$account" ]; then
    log_fail "gcloud is not signed in. Run: gcloud auth login"
    exit 1
  fi
  active="$$(gcloud config get-value project </dev/null 2>/dev/null || true)"
  if [ "$$active" != '$(PROJECT_ID)' ]; then
    log_fail "gcloud is using project '$$active' but your lab project is '$(PROJECT_ID)'. Run: gcloud config set project $(PROJECT_ID)"
    exit 1
  fi
endef

# Lab facts from Terraform outputs. Stops when the lab is not applied yet.
define load_lab
  $(require_config)
  if [ ! -d '$(TF_DIR)/.terraform' ]; then $(TF) init -input=false >/dev/null; fi
  docs_bucket="$$(tf_out docs_bucket)"
  if [ -z "$$docs_bucket" ]; then
    log_fail "Your lab is not applied yet. Run: make lab:apply"
    exit 1
  fi
  service_name="$$(tf_out service_name)"
  service_url="$$(tf_out service_url)"
  build_bucket="$$(tf_out build_bucket)"
  runtime_sa="$$(tf_out runtime_service_account)"
  build_sa="$$(tf_out build_service_account)"
  secret_name="$$(tf_out secret_name)"
  repository="$$(tf_out repository)"
  image="$$(tf_out image)"
endef

define confirm_change
  printf '\nAbout to %s in your project %s (region %s).\n' "$$ACTION" '$(PROJECT_ID)' '$(REGION)'
  printf 'Effect: %s\n' "$$EFFECT"
  printf 'Cost: a few cents at most from your $$5 credit; Cloud Run scales to zero.\n'
  if [ -n '$(ASSUME_YES)' ]; then
    log_warn "ARGS=--yes: typing prompt skipped; the project check still ran"
  else
    answer=""
    printf 'Type your project ID to continue: '
    if ! read -r answer; then answer=""; fi
    if [ "$$answer" != '$(PROJECT_ID)' ]; then
      log_info "Cancelled. Nothing was changed."
      exit 1
    fi
  fi
endef

# Build the image in Cloud Build as the build robot, then roll it out.
define build_and_deploy
  log_info "building the portal image in Cloud Build (2-3 minutes)"
  gcloud builds submit '$(APP_DIR)' --project='$(PROJECT_ID)' --region='$(REGION)' \
    --config='$(APP_DIR)/cloudbuild.yaml' --substitutions="_IMAGE=$$image" \
    --service-account="projects/$(PROJECT_ID)/serviceAccounts/$$build_sa" \
    --gcs-source-staging-dir="gs://$$build_bucket/source" --quiet
  log_info "rolling out the new image to Cloud Run"
  gcloud run services update "$$service_name" --project='$(PROJECT_ID)' --region='$(REGION)' --image="$$image" --quiet
endef

.PHONY: help check\:doctor check\:local check\:solution \
	terraform\:init terraform\:fmt terraform\:validate terraform\:plan terraform\:apply terraform\:destroy terraform\:outputs \
	dev\:up dev\:down dev\:logs app\:fmt app\:test app\:build app\:deploy \
	lab\:apply lab\:info lab\:passwords lab\:score lab\:reset lab\:destroy attack\:bucket attack\:registry

help:
	@cat <<'EOF'
	Workshop commands (run from the repository root).   [cloud] = changes Google Cloud

	Before and during the session
	  make check:doctor        Check tools, sign-in, project, and billing (read-only)
	  make lab:apply           [cloud] Create your lab and deploy the portal (one prompt)
	  make lab:info            Show your lab's names and portal URL (read-only)
	  make lab:passwords       Show the portal sign-in passwords (don't project it)
	  make lab:score           Scoreboard: which misconfigurations are fixed (read-only)
	  make lab:score ID=GCS-1  Check a single finding (read-only)
	  make attack:bucket       What can a stranger download from the bucket? (read-only)
	  make attack:registry     Can a stranger list your container images? (read-only)
	  make terraform:plan      Does Terraform match the cloud? (read-only)
	  make lab:reset           [cloud] Undo your fixes: back to the fresh, misconfigured lab
	  make lab:destroy         [cloud] Remove the whole lab

	Local development (Docker only, no Google Cloud)
	  make dev:up              Run the portal on http://localhost:8080 (Ctrl-C to stop)
	  make dev:logs            Follow the local portal and emulator logs
	  make dev:down            Stop the local portal and forget local uploads

	Maintainers
	  make check:local         Terraform and Go checks (no Google Cloud; passes before and after fixes)
	  make check:solution      Catalog guard on the unfixed baseline: markers, IDs, fix patch
	  make terraform:init      Initialise Terraform
	  make terraform:fmt       Check Terraform formatting
	  make terraform:validate  Validate the Terraform configuration
	  make terraform:apply     [cloud] Apply Terraform only (no image build)
	  make terraform:destroy   [cloud] Destroy Terraform resources only
	  make terraform:outputs   Show Terraform outputs
	  make app:fmt             Check Go formatting
	  make app:test            Vet and test the Go app
	  make app:build           Build the Go app
	  make app:deploy          [cloud] Rebuild the image and roll it out

	Add ARGS=--yes to skip the typing prompt. A wrong project always stops the command.
	EOF

check\:doctor:
	@$(common_helpers)
	log_info "check:doctor: tools"
	for tool in gcloud terraform make agy; do
	  if have_cmd "$$tool"; then log_ok "$$tool is installed"; else log_fail "$$tool is missing; install it (see README pre-work)"; fi
	done
	if have_cmd terraform; then
	  tf_version="$$(terraform version | head -n1 | sed -E 's/^Terraform v([0-9]+\.[0-9]+).*/\1/')"
	  if printf '1.11\n%s\n' "$$tf_version" | sort -V -C; then log_ok "terraform $$tf_version is 1.11 or newer"; else log_fail "terraform $$tf_version is too old; install 1.11 or newer"; fi
	fi
	if have_cmd docker; then log_ok "docker is installed (optional, for make dev:up)"; else log_warn "docker is missing; optional, only needed for make dev:up"; fi

	log_info "check:doctor: lab files"
	if [ -f '$(SKILL_DIR)/SKILL.md' ]; then log_ok "/cloud-inspector skill is present"; else log_fail "$(SKILL_DIR)/SKILL.md is missing; re-clone the repository"; fi
	if [ -f '$(TFVARS)' ]; then log_ok "$(TFVARS) is present"; else log_fail "$(TFVARS) is missing; copy $(TF_DIR)/terraform.tfvars.example and set project_id"; fi
	if [ -n '$(PROJECT_ID)' ] && [ '$(PROJECT_ID)' != 'your-workshop-project-id' ]; then log_ok "project_id is $(PROJECT_ID)"; else log_fail "project_id is not set in $(TFVARS)"; fi

	log_info "check:doctor: Google Cloud access"
	if have_cmd gcloud; then
	  account="$$(gcloud auth list --filter=status:ACTIVE --format='value(account)' </dev/null 2>/dev/null | head -n1 || true)"
	  if [ -n "$$account" ]; then log_ok "gcloud is signed in as $$account"; else log_fail "gcloud is not signed in; run: gcloud auth login"; fi
	  if gcloud auth application-default print-access-token </dev/null >/dev/null 2>&1; then log_ok "Application Default Credentials are available"; else log_fail "Application Default Credentials are missing; run: gcloud auth application-default login"; fi
	  active="$$(gcloud config get-value project </dev/null 2>/dev/null || true)"
	  if [ -n '$(PROJECT_ID)' ] && [ "$$active" = '$(PROJECT_ID)' ]; then log_ok "gcloud uses your lab project"; else log_fail "gcloud uses '$$active'; run: gcloud config set project $(PROJECT_ID)"; fi
	  if [ -n '$(PROJECT_ID)' ]; then
	    billing="$$(gcloud billing projects describe '$(PROJECT_ID)' --format='value(billingEnabled)' --quiet </dev/null 2>/dev/null || true)"
	    if [ "$$billing" = "True" ]; then log_ok "billing is enabled on $(PROJECT_ID)"; else log_fail "billing is not enabled on $(PROJECT_ID) (or cannot be read); link the billing account that holds your \$$5 credit"; fi
	    parent="$$(gcloud projects describe '$(PROJECT_ID)' --format='value(parent.type)' --quiet </dev/null 2>/dev/null || true)"
	    if [ "$$parent" = "organization" ]; then log_warn "$(PROJECT_ID) belongs to an organization; its policies may block the lab. Use a personal project with no organization."; else log_ok "$(PROJECT_ID) has no parent organization"; fi
	  fi
	fi

	if [ "$$FAILURES" -eq 0 ]; then log_ok "ready: all checks passed"; else log_fail "$$FAILURES check(s) failed"; exit 1; fi

check\:local:
	@$(common_helpers)
	log_info "check:local: lab.ps1 matches the Makefile (participant targets, catalog IDs, ASCII)"
	make_targets="$$(sed -n '/Before and during the session/,/Maintainers/p' Makefile | grep -oE 'make [a-z]+:[a-z]+' | awk '{print $$2}' | sort -u)"
	ps_targets="$$(grep -oE "^[[:space:]]*'[a-z]+:[a-z]+'[[:space:]]*=" lab.ps1 | grep -oE '[a-z]+:[a-z]+' | sort -u)"
	for t in $$(comm -23 <(printf '%s\n' $$make_targets) <(printf '%s\n' $$ps_targets)); do log_fail "lab.ps1 has no target $$t (make help lists it)"; done
	for t in $$(comm -13 <(printf '%s\n' $$make_targets) <(printf '%s\n' $$ps_targets)); do log_fail "lab.ps1 has target $$t that make help does not list"; done
	ps_ids="$$(grep -m1 '^\$$CatalogIds' lab.ps1 | grep -oE '[A-Z]+-[0-9]+' | tr '\n' ' ')"
	if [ "$$ps_ids" != '$(CATALOG_IDS) ' ]; then log_fail "lab.ps1 catalog IDs [$$ps_ids] differ from CATALOG_IDS [$(CATALOG_IDS)]"; fi
	if non_ascii="$$(LC_ALL=C grep -nP '[^\x00-\x7F]' lab.ps1)"; then log_fail "lab.ps1 must be ASCII only (Windows PowerShell 5.1 misreads UTF-8): line $$(printf '%s' "$$non_ascii" | cut -d: -f1 | paste -sd ',' -)"; fi
	if [ "$$FAILURES" -ne 0 ]; then exit 1; fi
	log_ok "lab.ps1 matches the Makefile"
	log_info "check:local: Terraform formatting and validation"
	$(TF) fmt -check -recursive
	$(TF) init -backend=false -input=false >/dev/null
	$(TF) validate -no-color
	log_info "check:local: Go formatting, vet, test, and build (needs Go)"
	unformatted="$$(cd $(APP_DIR) && gofmt -l .)"
	if [ -n "$$unformatted" ]; then log_fail "gofmt needed: $$unformatted"; exit 1; fi
	(cd $(APP_DIR) && go vet ./... && go test ./... && go build ./...)
	log_ok "local checks passed"

check\:solution:
	@$(common_helpers)
	log_info "check:solution: one marker per catalog ID"
	for id in $(CATALOG_IDS); do
	  count="$$(cat $(TF_DIR)/*.tf | grep -c "lab-misconfig: $$id\$$" || true)"
	  if [ "$$count" -eq 1 ]; then log_ok "$$id has exactly one marker"; else log_fail "$$id has $$count markers in $(TF_DIR)/*.tf; want exactly 1"; fi
	done
	marker_ids="$$(grep -ho 'lab-misconfig: [A-Z0-9-]*' $(TF_DIR)/*.tf | awk '{print $$2}' | sort -u | tr '\n' ' ')"
	reference_ids="$$(grep -ho '^## [A-Z]*-[0-9]*$$' $(SKILL_DIR)/references/*.md | awk '{print $$2}' | grep -v '^RUN-0$$' | sort -u | tr '\n' ' ')"
	catalog_ids="$$(printf '%s\n' $(CATALOG_IDS) | sort -u | tr '\n' ' ')"
	if [ "$$marker_ids" = "$$catalog_ids" ]; then log_ok "Terraform markers match the catalog"; else log_fail "Terraform markers [$$marker_ids] differ from the catalog [$$catalog_ids]"; fi
	if [ "$$reference_ids" = "$$catalog_ids" ]; then log_ok "skill references match the catalog"; else log_fail "skill references [$$reference_ids] differ from the catalog [$$catalog_ids]"; fi

	log_info "check:solution: the fix patch applies and validates"
	tmp="$$(mktemp -d)"
	trap 'rm -rf "$$tmp"' EXIT
	mkdir -p "$$tmp/$(TF_DIR)"
	cp $(TF_DIR)/*.tf $(TF_DIR)/.terraform.lock.hcl "$$tmp/$(TF_DIR)/"
	if [ ! -d '$(TF_DIR)/.terraform' ]; then $(TF) init -backend=false -input=false >/dev/null; fi
	ln -s "$$PWD/$(TF_DIR)/.terraform" "$$tmp/$(TF_DIR)/.terraform"
	if (cd "$$tmp" && git apply "$$OLDPWD/$(PATCH)"); then log_ok "fix patch applies"; else log_fail "fix patch does not apply to $(TF_DIR)/"; fi
	if [ "$$FAILURES" -eq 0 ]; then
	  if terraform -chdir="$$tmp/$(TF_DIR)" validate -no-color >/dev/null; then log_ok "fixed Terraform validates"; else log_fail "fixed Terraform does not validate"; fi
	  if grep -q 'allUsers\|allAuthenticatedUsers' "$$tmp/$(TF_DIR)/storage.tf" "$$tmp/$(TF_DIR)/secrets.tf" "$$tmp/$(TF_DIR)/registry.tf"; then log_fail "fixed Terraform still has public members outside run.tf"; else log_ok "fixed Terraform has no accidental public members"; fi
	fi
	if [ "$$FAILURES" -eq 0 ]; then log_ok "catalog guard passed"; else log_fail "$$FAILURES catalog check(s) failed"; exit 1; fi

terraform\:init:
	@$(TF) init -input=false

terraform\:fmt:
	@$(TF) fmt -check -recursive

terraform\:validate:
	@$(TF) init -backend=false -input=false >/dev/null
	$(TF) validate

terraform\:outputs:
	@$(TF) output

terraform\:plan:
	@$(common_helpers)
	$(require_config)
	log_info "terraform:plan: comparing Terraform with your cloud (read-only, changes nothing)"
	if [ ! -d '$(TF_DIR)/.terraform' ]; then $(TF) init -input=false >/dev/null; fi
	$(TF) plan -input=false -lock=false -no-color

terraform\:apply:
	@$(common_helpers)
	$(require_lab)
	ACTION='apply Terraform' EFFECT='creates or updates the lab infrastructure (no image build)'
	$(confirm_change)
	$(TF) init -input=false >/dev/null
	$(TF) apply -auto-approve -input=false

terraform\:destroy:
	@$(common_helpers)
	$(require_lab)
	ACTION='destroy Terraform resources' EFFECT='deletes every Terraform-managed lab resource'
	$(confirm_change)
	$(TF) init -input=false >/dev/null
	$(TF) destroy -auto-approve -input=false

dev\:up:
	@$(common_helpers)
	if ! have_cmd docker; then log_fail "Docker is not installed; install Docker Desktop or Docker Engine with Compose v2"; exit 1; fi
	log_info "dev:up: starting HimaDocs on http://localhost:$(PORTAL_PORT) (sign in as ayu or bima; the passwords are on the sign-in page); stop with Ctrl-C"
	log_info "dev:up: saving a file under app/ rebuilds the portal automatically"
	$(COMPOSE) up --build --watch

dev\:down:
	@$(COMPOSE) down -v --remove-orphans

dev\:logs:
	@$(COMPOSE) logs -f

app\:fmt:
	@cd $(APP_DIR) && test -z "$$(gofmt -l .)"

app\:test:
	@cd $(APP_DIR) && go vet ./... && go test ./...

app\:build:
	@cd $(APP_DIR) && go build ./...

app\:deploy:
	@$(common_helpers)
	$(require_lab)
	$(load_lab)
	ACTION='rebuild and deploy the portal' EFFECT='builds a new image in Cloud Build and rolls it out to Cloud Run'
	$(confirm_change)
	$(build_and_deploy)
	log_ok "app:deploy complete: $$service_url"

lab\:apply:
	@$(common_helpers)
	$(require_lab)
	ACTION='create your lab' EFFECT='turns on the needed APIs, creates the misconfigured lab, uploads fake documents, and deploys the portal (5-7 minutes)'
	$(confirm_change)
	log_info "lab:apply: creating the infrastructure with Terraform"
	$(TF) init -input=false >/dev/null
	$(TF) apply -auto-approve -input=false
	$(load_lab)
	log_info "lab:apply: uploading the fake seed documents"
	gcloud storage cp seed/* "gs://$$docs_bucket/" --project='$(PROJECT_ID)' --quiet
	$(build_and_deploy)
	log_ok "lab:apply complete"
	log_ok "portal: $$service_url  (sign in as ayu or bima; passwords: make lab:passwords)"
	log_info "next: make lab:score"

lab\:info:
	@$(common_helpers)
	$(load_lab)
	printf 'project: %s\n' '$(PROJECT_ID)'
	printf 'region: %s\n' '$(REGION)'
	printf 'portal_url: %s\n' "$$service_url"
	printf 'service_name: %s\n' "$$service_name"
	printf 'docs_bucket: %s\n' "$$docs_bucket"
	printf 'build_bucket: %s\n' "$$build_bucket"
	printf 'runtime_service_account: %s\n' "$$runtime_sa"
	printf 'build_service_account: %s\n' "$$build_sa"
	printf 'secret_name: %s\n' "$$secret_name"
	printf 'repository: %s\n' "$$repository"
	printf 'image: %s\n' "$$image"

# Prints secrets. Kept out of lab:info on purpose: the agent reads lab:info.
lab\:passwords:
	@$(common_helpers)
	$(load_lab)
	sign_in="$$($(TF) output -raw portal_sign_in 2>/dev/null || true)"
	if [ -z "$$sign_in" ]; then
	  log_fail "Your lab was created before the portal had passwords. Run: make lab:apply"
	  exit 1
	fi
	log_warn "lab:passwords: these are your lab's sign-in passwords; do not show this on a projector or paste it into a chat"
	printf 'portal_url: %s\n' "$$service_url"
	printf '%s\n' "$$sign_in"

lab\:score:
	@$(common_helpers)
	$(require_lab)
	$(load_lab)
	P='$(PROJECT_ID)'; R='$(REGION)'
	fixed=0
	line() { printf '%-7s %-5s %s\n' "$$1" "$$2" "$$3"; }
	public_members() { "$$@" --project="$$P" --flatten='bindings[].members' --format='value(bindings.role,bindings.members)' --quiet </dev/null 2>/dev/null | { grep -E '[[:space:]](allUsers|allAuthenticatedUsers)$$' || true; } | tr '\t' ' ' | paste -sd ',' -; }
	verdict() {
	  case "$$3" in
	    yes) line "$$1" PASS "$$2"; fixed=$$((fixed + 1)) ;;
	    no) line "$$1" FAIL "$$2: $$4" ;;
	    *) line "$$1" ERROR "$$2: could not read it (check your sign-in and project)" ;;
	  esac
	}
	check() {
	  case "$$1" in
	    GCS-1)
	      if out="$$(public_members gcloud storage buckets get-iam-policy "gs://$$docs_bucket")"; then
	        if [ -z "$$out" ]; then verdict GCS-1 "Documents bucket is private" yes; else verdict GCS-1 "Public documents bucket" no "$$out"; fi
	      else verdict GCS-1 "Documents bucket access" error; fi ;;
	    GCS-2)
	      if out="$$(gcloud storage buckets describe "gs://$$docs_bucket" --project="$$P" --format='value(public_access_prevention)' --quiet </dev/null 2>/dev/null)"; then
	        if [ "$$out" = enforced ]; then verdict GCS-2 "Public access prevention enforced" yes; else verdict GCS-2 "Public access prevention not enforced" no "$$out"; fi
	      else verdict GCS-2 "Public access prevention" error; fi ;;
	    IAM-1)
	      if out="$$(gcloud projects get-iam-policy "$$P" --flatten='bindings[].members' --filter="bindings.members=serviceAccount:$$runtime_sa AND (bindings.role=roles/owner OR bindings.role=roles/editor OR bindings.role=roles/viewer)" --format='value(bindings.role)' --quiet </dev/null 2>/dev/null | paste -sd ',' -)"; then
	        if [ -z "$$out" ]; then verdict IAM-1 "Portal robot has no project-wide role" yes; else verdict IAM-1 "Portal robot is project-wide" no "$$out"; fi
	      else verdict IAM-1 "Portal robot role" error; fi ;;
	    IAM-2)
	      if out="$$(gcloud iam service-accounts keys list --iam-account="$$runtime_sa" --project="$$P" --managed-by=user --format='value(name.basename(),validBeforeTime)' --quiet </dev/null 2>/dev/null | tr '\t' ' ' | paste -sd ',' -)"; then
	        if [ -z "$$out" ]; then verdict IAM-2 "Portal robot has no keys" yes; else verdict IAM-2 "Long-lived robot key" no "$$out"; fi
	      else verdict IAM-2 "Robot keys" error; fi ;;
	    SM-1)
	      if out="$$(gcloud projects get-iam-policy "$$P" --flatten='bindings[].members' --filter="bindings.members=serviceAccount:$$runtime_sa AND bindings.role=roles/secretmanager.secretAccessor" --format='value(bindings.role)' --quiet </dev/null 2>/dev/null | paste -sd ',' -)"; then
	        if [ -z "$$out" ]; then verdict SM-1 "Portal robot reads only its own secrets" yes; else verdict SM-1 "Portal robot can read every secret" no "$$out"; fi
	      else verdict SM-1 "Secret access" error; fi ;;
	    AR-1)
	      if out="$$(public_members gcloud artifacts repositories get-iam-policy "$$repository" --location="$$R")"; then
	        if [ -z "$$out" ]; then verdict AR-1 "Image repository is private" yes; else verdict AR-1 "Public image repository" no "$$out"; fi
	      else verdict AR-1 "Image repository access" error; fi ;;
	    RUN-0)
	      line RUN-0 INFO "Portal is public by design: this is the website" ;;
	    CODIFY)
	      plan_out="$$(mktemp)"
	      set +e; $(TF) plan -detailed-exitcode -lock=false -input=false -no-color >"$$plan_out" 2>&1; code=$$?; set -e
	      case "$$code" in
	        0) line CODIFY PASS "Terraform matches the cloud (plan: no changes)" ;;
	        2) line CODIFY FAIL "Terraform would change: $$(grep -E '^  # [^ ]+ (will|must)' "$$plan_out" | awk '{print $$2}' | paste -sd ',' -)" ;;
	        *) line CODIFY ERROR "terraform plan failed; run make terraform:plan to see why" ;;
	      esac
	      rm -f "$$plan_out" ;;
	    *) log_fail "unknown ID '$$1'; use one of $(CATALOG_IDS) RUN-0 CODIFY"; exit 1 ;;
	  esac
	}
	if [ -n '$(ID)' ]; then check '$(ID)'; exit 0; fi
	printf 'Lab score for %s\n' "$$P"
	for id in $(CATALOG_IDS) RUN-0 CODIFY; do check "$$id"; done
	printf 'Fixed: %d/6\n' "$$fixed"

attack\:bucket:
	@$(common_helpers)
	$(load_lab)
	url="https://storage.googleapis.com/$$docs_bucket/anggota-2026.csv"
	log_info "attack:bucket: a stranger with no Google account downloads $$url"
	body="$$(mktemp)"
	code="$$(curl -s -o "$$body" -w '%{http_code}' "$$url" || true)"
	if [ "$$code" = "200" ]; then
	  printf 'EXPOSED  HTTP 200: the member list is public. First lines:\n'
	  head -n 4 "$$body"
	else
	  printf 'BLOCKED  HTTP %s: strangers cannot read the bucket\n' "$$code"
	fi
	rm -f "$$body"

attack\:registry:
	@$(common_helpers)
	$(load_lab)
	host='$(REGION)-docker.pkg.dev'
	path="$(PROJECT_ID)/$$repository/portal"
	log_info "attack:registry: a stranger with no Google account lists the images in $$host/$$path"
	token="$$(curl -s "https://$$host/v2/token?service=$$host&scope=repository:$$path:pull" | sed -n 's/.*"token"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' || true)"
	code="$$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $$token" "https://$$host/v2/$$path/tags/list" || true)"
	if [ "$$code" = "200" ]; then
	  printf 'EXPOSED  HTTP 200: anyone can list and pull your portal image\n'
	else
	  printf 'BLOCKED  HTTP %s: strangers cannot see your images\n' "$$code"
	fi

lab\:reset:
	@$(common_helpers)
	$(require_lab)
	ACTION='reset your lab' EFFECT='restores terraform/*.tf from git (your Terraform edits are lost) and re-applies the misconfigured lab'
	$(confirm_change)
	git checkout HEAD -- '$(TF_DIR)/*.tf'
	log_ok "Terraform files restored from git"
	$(TF) init -input=false >/dev/null
	$(TF) apply -auto-approve -input=false
	log_ok "lab:reset complete: run make lab:score (expect Fixed: 0/6)"

lab\:destroy:
	@$(common_helpers)
	$(require_lab)
	ACTION='remove your lab' EFFECT='deletes the buckets and documents, image repository, secret, robots, and the Cloud Run service'
	$(confirm_change)
	$(TF) init -input=false >/dev/null
	$(TF) destroy -auto-approve -input=false
	log_info "lab:destroy: looking for leftovers"
	P='$(PROJECT_ID)'; R='$(REGION)'; N='$(APP_NAME)'
	leftovers=0
	exists() { "$$@" --project="$$P" --quiet </dev/null >/dev/null 2>&1; }
	report() { local what="$$1"; shift; if exists "$$@"; then log_warn "$$what still exists"; leftovers=1; else log_ok "$$what is gone"; fi; }
	report "bucket gs://$$P-$$N-docs" gcloud storage buckets describe "gs://$$P-$$N-docs"
	report "bucket gs://$$P-$$N-build" gcloud storage buckets describe "gs://$$P-$$N-build"
	report "Cloud Run service $$N" gcloud run services describe "$$N" --region="$$R"
	report "repository $$N" gcloud artifacts repositories describe "$$N" --location="$$R"
	report "secret $$N-session-key" gcloud secrets describe "$$N-session-key"
	report "secret $$N-accounts" gcloud secrets describe "$$N-accounts"
	report "robot $$N-app" gcloud iam service-accounts describe "$$N-app@$$P.iam.gserviceaccount.com"
	report "robot $$N-build" gcloud iam service-accounts describe "$$N-build@$$P.iam.gserviceaccount.com"
	if [ "$$leftovers" -eq 0 ]; then
	  log_ok "lab:destroy complete: nothing left. To be 100% sure nothing is billed, you can also delete the project: gcloud projects delete $$P"
	else
	  log_fail "lab:destroy finished with leftovers; delete them in the console or run make lab:destroy again"
	  exit 1
	fi
