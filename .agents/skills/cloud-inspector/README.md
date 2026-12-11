# /cloud-inspector

The agy skill participants use to find, understand, and fix the lab's cloud misconfigurations, one service at a time. This README is for people; agy reads [`SKILL.md`](SKILL.md). Cloud words are explained in the [README glossary](../../../README.md#glossary).

## Using it

Start `agy` in the repository root. Skills in `.agents/skills/` load automatically, so `/cloud-inspector` is available without any setup. Name a service in plain words:

```
/cloud-inspector please find is there any missconfig in service GCS
/cloud-inspector check IAM for the portal robot
/cloud-inspector check Secret Manager
/cloud-inspector check Artifact Registry
/cloud-inspector check Cloud Run
```

agy replies in the language you write in, and asks for your "yes" in chat before every fix and every Terraform edit.

## The round

For each finding of the chosen service:

1. **Inspect:** run the read-only `gcloud` check and report FAIL, PASS, or INFO with the evidence.
2. **Attacker view** (GCS-1, AR-1): `make attack:bucket` or `make attack:registry` shows `EXPOSED`.
3. **Fix live:** after your yes, run the `gcloud` fix and check again (PASS; the attacker view now shows `BLOCKED`).
4. **Drift:** `make terraform:plan` shows Terraform would put the problem back.
5. **Codify:** after your yes, edit the block at its `# lab-misconfig: <ID>` marker.
6. **Close:** `make terraform:plan` is clean for that finding; `make lab:score` shows progress.

The facilitator's word-for-word round scripts are in [docs/facilitator.md](../../../docs/facilitator.md).

## The findings

| ID | Service | Finding | Terraform file |
|---|---|---|---|
| GCS-1 | Cloud Storage | Public documents bucket | `storage.tf` |
| GCS-2 | Cloud Storage | Public access prevention not enforced | `storage.tf` |
| IAM-1 | IAM | Portal robot is project Owner | `iam.tf` |
| IAM-2 | IAM | Long-lived robot key | `iam.tf` |
| SM-1 | Secret Manager | Secret readable by any Google account | `secrets.tf` |
| AR-1 | Artifact Registry | Public image repository | `registry.tf` |
| RUN-0 | Cloud Run | Portal is public: INFO only, public by design | none |

`make lab:score` checks all of them without agy, and also reports CODIFY: whether `terraform plan` shows no changes.

## What is in this folder

| File | Purpose |
|---|---|
| `SKILL.md` | agy's instructions: service routing, the round, the report template, guardrails |
| `references/storage.md`, `iam.md`, `secret-manager.md`, `artifact-registry.md`, `cloud-run.md` | The catalog: for each finding, the plain-language explanation, analogy, check command, pass condition, live fix, Terraform change, and talking point. agy loads only the file for the chosen service |
| `references/terraform-fixes.patch` | The canonical Terraform fix for all six findings, as one patch |
| `README.md` | This guide (not used by agy) |

If agy is not available, a facilitator can run the same rounds by hand from the reference files.

## Adding or changing a finding

The catalog lives in four places that must agree. After any change:

1. **Terraform:** exactly one `# lab-misconfig: <ID>` marker above the resource or attribute. Nothing else may reference a marked block, so deleting it still validates. Keep the matching least-privilege permission in place so the portal works after the fix.
2. **Reference file:** a `## <ID>` heading in the right `references/<service>.md`, with every field the other findings have. A new service also needs a row in the routing table in `SKILL.md`.
3. **Makefile:** add the ID to `CATALOG_IDS` and a matching case in the `lab:score` target.
4. **Patch:** regenerate `references/terraform-fixes.patch` from the unfixed Terraform so it contains the fix.

Then run, on the unfixed baseline:

```sh
make check:solution   # markers, IDs, and the patch agree; the patched Terraform validates
make check:local      # Terraform and Go checks
```

Finally, rehearse the round in a scratch project with the checklist in [docs/facilitator.md](../../../docs/facilitator.md#rehearsal-checklist-before-every-event).
