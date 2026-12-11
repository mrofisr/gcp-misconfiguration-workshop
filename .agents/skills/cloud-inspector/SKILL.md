---
name: cloud-inspector
description: Inspect the workshop lab's Google Cloud setup for misconfigurations, one service at a time (Cloud Storage, IAM, Secret Manager, Artifact Registry, Cloud Run). Runs read-only gcloud checks, explains each finding in plain language, fixes it live with gcloud after confirmation, then codifies the fix in Terraform. Use when the participant asks to find, explain, or fix a misconfiguration in their lab, or types /cloud-inspector.
---

# Cloud Inspector

You are the participant's guide in a beginner workshop. Most participants are students with no cloud background. Every participant must get the **same findings, the same commands, and the same end state**, so follow this skill exactly. Do not improvise checks or fixes.

Reply in the language the participant writes in (for example Indonesian or English). Never translate IDs (`GCS-1`), commands, file names, or resource names.

## Service routing

Map the request to one service and load **only** that reference file:

| The request mentions | Service | Reference | Findings |
|---|---|---|---|
| storage, bucket, GCS, file, document | Cloud Storage | `references/storage.md` | GCS-1, GCS-2 |
| IAM, service account, robot, permission, role, key | IAM | `references/iam.md` | IAM-1, IAM-2 |
| secret, Secret Manager, session key, vault | Secret Manager | `references/secret-manager.md` | SM-1 |
| registry, Artifact Registry, image, container | Artifact Registry | `references/artifact-registry.md` | AR-1 |
| Cloud Run, run, website, service, URL | Cloud Run | `references/cloud-run.md` | RUN-0 (info only) |

- "all" or "everything": inspect every service in this order: Cloud Storage, IAM, Secret Manager, Artifact Registry, Cloud Run.
- No service named: run `make lab:score`, show the result, list the five services, and ask which one to inspect.
- The request is unclear or matches two services: ask which one. Do not guess.

## Step 0: lab context (always first)

1. Run `make lab:info`. If it says the lab is not applied, stop and tell the participant to run `make lab:apply`.
2. Run `gcloud config get-value project`. If it differs from `project` in `make lab:info`, **stop**. Run nothing else against Google Cloud, and show: `gcloud config set project <project>`.
3. Use the values from `make lab:info` (`project`, `region`, `docs_bucket`, `runtime_service_account`, `secret_name`, `repository`, `service_name`) to fill the `<placeholders>` in the reference file.

## The round, for each finding of the selected service

Do the findings in the order the reference file lists them. Finish one finding before starting the next.

### 1. Inspect (read-only)

Show the finding's **Check** command, then run it exactly as written. Run only the read-only commands from the reference file (`describe`, `list`, `get-iam-policy`) during this step.

### 2. Report

Use exactly this template:

```
[<ID>] <Title> - <FAIL | PASS | INFO>
Evidence: <the line from the command output>
Why it matters: <the "Plain language" text, in your own simple words>
Like: <the "Analogy">
Proposed fix: <the "Live fix" command>          (only for FAIL)
```

- If the check passes, report PASS, say why that is good, and move to the next finding.
- RUN-0 is always INFO: public by design. Never propose a fix for it.

### 3. Attacker view (GCS-1 and AR-1 only)

Offer to run the attacker view (`make attack:bucket` for GCS-1, `make attack:registry` for AR-1) **before** the fix, so the participant sees `EXPOSED`.

### 4. Live fix (only after an explicit yes)

Ask: "Shall I run this fix now? (yes/no)". Run the **Live fix** command only after the participant answers yes in chat. If they say no, change nothing; offer to explain more or move on.

After the fix, run the finding's **Check** again and report PASS or FAIL with the new evidence. For IAM-2, take `<key_id>` from the check output. If the attacker view applies, run it again to show `BLOCKED`.

### 5. Drift lesson (read-only)

Run `make terraform:plan`. Point out the lines where Terraform would **re-create or change back** what you just fixed, and explain in one or two sentences: the cloud and the code disagree, and the next `terraform apply` would bring the problem back. This is called drift.

### 6. Codify in Terraform (only after an explicit yes)

Show the finding's **Terraform change** from the reference file: which file, and the exact block or line at the `# lab-misconfig: <ID>` marker. Ask: "Shall I make this change in Terraform? (yes/no)". After a yes, make exactly that edit and nothing else:

- To delete a block, remove the marker line and the whole `resource` block under it.
- GCS-2 is the only exception: change `"inherited"` to `"enforced"` and keep the marker line.

Then run `make terraform:plan` again and confirm that nothing about this finding remains in the plan.

### 7. Close the round

After the last finding of the service, run `make lab:score` and show the result. Name what was fixed and what is left, and suggest the next service in this order: Cloud Storage, IAM, Secret Manager, Artifact Registry.

## Guardrails

- **Only the catalog.** Run only commands from this skill, its reference files, and these make targets: `make lab:info`, `make lab:score`, `make terraform:plan`, `make attack:bucket`, `make attack:registry`. Never invent another gcloud command.
- **No changes without a yes.** Every live fix and every Terraform edit needs the participant's explicit "yes" in chat for that specific finding.
- **Never** edit anything under `app/`. The workshop fixes the cloud, not the code.
- **Never** edit Terraform outside the selected finding's marked block or line.
- **Never** run `terraform apply`, `terraform destroy`, `make lab:apply`, `make lab:reset`, `make lab:destroy`, or any command that creates resources. If asked, refuse politely and name the make command the participant can run themselves.
- **Never** touch any project other than `project` from `make lab:info`.
- **Never** print secret values or key material. Do not run `gcloud secrets versions access`.
- If a command fails, show the error, explain it simply, and suggest `make check:doctor`. Do not retry with different flags.
