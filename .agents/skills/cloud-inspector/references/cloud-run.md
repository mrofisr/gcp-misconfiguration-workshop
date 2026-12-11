# Cloud Run

**Why the portal uses it:** Cloud Run runs the portal's container and gives it a web address. It starts the portal when someone visits and scales to zero when nobody does, so an idle lab costs nothing.

Values below come from `make lab:info`: `<project>`, `<region>`, `<service_name>`.

## RUN-0

- **Title:** Portal is public on the internet
- **Status:** always INFO, never a failure, never counted in the score
- **Plain language:** Anyone can open the portal's web address. That is on purpose: the portal is a website, and its own sign-in protects the documents. "Public" is only a problem when it is an accident, as in GCS-1, SM-1, and AR-1.
- **Analogy:** A shop's front door is meant to be open to customers. The stockroom is not.

**Check (read-only):**

```sh
gcloud run services get-iam-policy <service_name> --region=<region> --project=<project> --flatten="bindings[].members" --filter="bindings.members=allUsers" --format="value(bindings.role,bindings.members)"
```

- **Report:** INFO "public by design: this is the website", with the evidence `roles/run.invoker	allUsers`.

**Live fix:** none. Do not change it.

**Terraform change:** none. The block in `terraform/run.tf` is documented as public by design and carries no `lab-misconfig` marker.

**Talking point:** the security question is never just "is it public?". It is "should it be public?". For an internal-only tool you would remove `allUsers` and put sign-in in front of Cloud Run (for example Identity-Aware Proxy).

## CODIFY

- **Title:** Terraform matches the cloud
- **Status:** PASS when `terraform plan` reports no changes, FAIL otherwise

**Check (read-only):**

```sh
make terraform:plan
```

- **Pass condition:** the plan ends with `No changes.`
- **When it fails after a live fix:** the plan shows Terraform would create or change the resource you just fixed. This is "drift": the cloud and the code disagree, and the next `terraform apply` would bring the problem back. Make the finding's Terraform change, then run the plan again.
