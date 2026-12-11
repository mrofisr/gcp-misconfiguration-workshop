# /cloud-inspector

The agy skill participants use to find, understand, and fix the problems hidden in the lab's cloud setup, one service at a time. This README is for people; agy reads [`SKILL.md`](SKILL.md). Cloud words are explained in the [README glossary](../../../README.md#glossary).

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
2. **Attacker view**, where the skill offers it: a `make attack:*` command shows what a stranger can reach.
3. **Fix live:** after your yes, run the `gcloud` fix and check again until it reports PASS.
4. **Drift:** `make terraform:plan` shows Terraform would put the problem back.
5. **Codify:** after your yes, edit the block at its `# lab-misconfig: <ID>` marker.
6. **Close:** `make terraform:plan` is clean for that finding; `make lab:score` shows progress.

The facilitator's word-for-word round scripts are in [docs/facilitator.md](../../../docs/facilitator.md).

## Solve one problem area at a time

Work through the services in this order. Each prompt starts one round for that service.

| Service | Type in agy |
|---|---|
| Cloud Storage | `/cloud-inspector please find is there any missconfig in service GCS` |
| IAM | `/cloud-inspector check IAM for the portal robot` |
| Secret Manager | `/cloud-inspector check Secret Manager` |
| Artifact Registry | `/cloud-inspector check Artifact Registry` |
| Cloud Run | `/cloud-inspector check Cloud Run` |

For each answer:

1. Read the report: the status, the evidence line, and why it matters.
2. If it is a FAIL, answer `yes` to run the live fix, or `no` to ask more first.
3. Look at the drift in `make terraform:plan`, then answer `yes` to let agy edit the Terraform file.
4. Run `make lab:score` to see your progress. `make lab:score ID=<ID>` re-checks one finding by the ID from the report.

When every service is done, `make lab:score` shows everything fixed and CODIFY PASS.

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
