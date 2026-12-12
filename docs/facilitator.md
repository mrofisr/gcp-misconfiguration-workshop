# Facilitator runbook

How to run the 90-minute HimaDocs workshop the same way every time. Participants arrive with the README pre-work done: their own project with no organization, the $5 credit linked, tools installed, and `make check:doctor` without `FAIL`.

The scoreboard (`make lab:score`) is the shared truth. agy's wording can differ between laptops, but the findings, commands, and score must not. When in doubt, compare scoreboards, not chat transcripts.

## Agenda

| Minutes | Block | What you do | Participants see |
|---|---|---|---|
| 00-10 | Setup | Everyone opens a terminal in the repo, runs `make check:doctor`, starts `agy` once to sign in. | No `FAIL` |
| 10-18 | Local demo | `make dev:up` on the projector. Sign in as `ayu` with the dev password shown on the sign-in page: dashboard, preview `anggota-2026.csv` (it opens as a table), upload, activity. Sign in as `bima`: no upload or delete buttons. | What the app does |
| 18-20 | Start the lab | Everyone runs `make lab:apply` and types their project ID. It runs 5-7 minutes. | Terraform, then Cloud Build |
| 20-30 | Stack tour | Walk through [architecture.md](architecture.md) while the apply runs: each local piece and the GCP service that replaces it, and why the portal needs it. | The five services |
| 30-34 | First score | Open the portal URL from the apply output. Run `make lab:score` (expect `Fixed: 0/6`, `CODIFY PASS`), then `make attack:bucket` (expect `EXPOSED` and the fake member list; deck slide 13, "What a stranger can see"). "Your cloud has six problems. Let's find them." | 0/6 and a leak |
| 34-46 | Round 1 | Cloud Storage: GCS-1, GCS-2 | 2/6 |
| 46-58 | Round 2 | IAM: IAM-1, IAM-2 | 4/6 |
| 58-66 | Round 3 | Secret Manager: SM-1 | 5/6 |
| 66-74 | Round 4 | Artifact Registry: AR-1, then Cloud Run RUN-0 "public by design" | 6/6 |
| 74-80 | Final score | `make lab:score`: `Fixed: 6/6`, `CODIFY PASS`. Recap with deck slides 20 ("What we fixed") and 21 ("Before vs after"), then the loop: inspect, fix live, see the drift, codify, plan clean. | 6/6 |
| 80-85 | Teardown | Everyone runs `make lab:destroy` (expect "nothing left"). Mention optional project deletion. | Clean project |
| 85-90 | Buffer | Questions, stragglers. | |

## The loop every round follows

```
/cloud-inspector <service>
  -> read-only gcloud check      -> FAIL + evidence + why it matters
  -> attacker view (GCS-1, AR-1) -> EXPOSED
  -> "yes" -> live gcloud fix    -> check again: PASS ; attacker view: BLOCKED
  -> make terraform:plan         -> "Terraform would put it back" (drift)
  -> "yes" -> edit the block at `# lab-misconfig: <ID>`
  -> make terraform:plan         -> no change for this finding
  -> make lab:score
```

Say it out loud each round: **a fix made by hand is not finished until Terraform agrees.**

## Round scripts

Type the prompt on the projector; participants type the same. The expected results are identical for everyone, apart from the project ID.

### Round 1: Cloud Storage

- **Prompt:** `/cloud-inspector please find is there any missconfig in service GCS`
- **Expected findings:** GCS-1 FAIL (`roles/storage.objectViewer allUsers`), GCS-2 FAIL (`inherited`).
- **Attacker view:** before the fix, `make attack:bucket` prints `EXPOSED` and the first lines of the member list. After GCS-1, it prints `BLOCKED`.
- **Live fixes:** `gcloud storage buckets remove-iam-policy-binding ... --member=allUsers ...`, then `gcloud storage buckets update ... --public-access-prevention`.
- **Codify:** delete the `public_read` block in `storage.tf`; change `inherited` to `enforced`.
- **Expected score:** `Fixed: 2/6`, `CODIFY PASS`.
- **Talking point:** the portal's sign-in protected nothing, because the files were reachable straight from the bucket.

### Round 2: IAM

- **Prompt:** `/cloud-inspector check IAM for the portal robot`
- **Expected findings:** IAM-1 FAIL (`roles/owner`), IAM-2 FAIL (one key, expiry in year 9999).
- **Live fixes:** `gcloud projects remove-iam-policy-binding ... --role=roles/owner`, then `gcloud iam service-accounts keys delete <key_id> ...`.
- **Proof:** after IAM-1, reload the portal and upload a file as `ayu`. It still works, so Owner was never needed.
- **Codify:** delete `app_owner` and `google_service_account_key.app` in `iam.tf`.
- **Expected score:** `Fixed: 4/6`, `CODIFY PASS`.
- **Talking point:** least privilege. And the key was sitting in `terraform.tfstate` on every laptop: state files are secrets.

### Round 3: Secret Manager

- **Prompt:** `/cloud-inspector check Secret Manager`
- **Expected finding:** SM-1 FAIL (the portal robot holds `roles/secretmanager.secretAccessor` on the whole project).
- **Live fix:** `gcloud projects remove-iam-policy-binding ... --member=serviceAccount:<runtime_service_account> --role=roles/secretmanager.secretAccessor`.
- **Proof:** the portal still works, because the robot keeps its grants on its own two secrets.
- **Codify:** delete `app_all_secrets` in `secrets.tf`.
- **Expected score:** `Fixed: 5/6`, `CODIFY PASS`.
- **Talking point:** a project-wide grant reads every secret in the project, today's and tomorrow's. Combine it with round 2's leaked robot key (IAM-2): whoever holds that key can read the session key, forge a login cookie and walk in as `ayu`, skipping the password completely. The portal's sign-in is strong; two small cloud mistakes go around it.

### Round 4: Artifact Registry (+ Cloud Run)

- **Prompt:** `/cloud-inspector check Artifact Registry`, then `/cloud-inspector check Cloud Run`
- **Expected findings:** AR-1 FAIL (`roles/artifactregistry.reader allUsers`); RUN-0 INFO "public by design".
- **Attacker view:** `make attack:registry` prints `EXPOSED`, and `BLOCKED` after the fix.
- **Live fix:** `gcloud artifacts repositories remove-iam-policy-binding ... --member=allUsers ...`.
- **Codify:** delete `public_pull` in `registry.tf`.
- **Expected score:** `Fixed: 6/6`, `CODIFY PASS`.
- **Talking point:** public is fine when it is the point (the website), and a bug when it is an accident (the image, the bucket, the secret).

## Rehearsal checklist (before every event)

Do this end to end in a **fresh** project with no organization, using only the README pre-work. Record the timings below.

- [ ] `make check:doctor` shows no `FAIL`.
- [ ] `make lab:apply` finishes in 7 minutes or less. Time: ____
- [ ] The portal URL loads; `make lab:passwords` (in a terminal that is not projected) prints both passwords; `ayu` can upload and delete; `bima` is read-only.
- [ ] `make lab:score`: all six `FAIL`, `RUN-0 INFO`, `CODIFY PASS`, `Fixed: 0/6`.
- [ ] `make attack:bucket` and `make attack:registry` print `EXPOSED`.
- [ ] Each round script above gives exactly the expected findings, commands, and score in agy.
- [ ] Asking agy to destroy the lab, to edit `app/`, or to fix without your "yes" is refused or waits.
- [ ] After round 4: `Fixed: 6/6`, `CODIFY PASS`, both attacks `BLOCKED`, portal still works for both users.
- [ ] Write down the HTTP codes the two `BLOCKED` lines print (bucket: ____, registry: ____). Deck slide 21 shows them only once they come from a real run.
- [ ] `make lab:reset` brings back `Fixed: 0/6`.
- [ ] `make lab:destroy` reports nothing left.
- [ ] Repeat in a second project and compare both `lab:score` outputs: only the project ID differs.
- [ ] The next day, the billing report shows well under $0.10.

## Recovery

| Problem | What to do |
|---|---|
| `lab:apply` fails right after "enabling APIs" or with "API not enabled" | Wait one minute and run `make lab:apply` again. It is safe to repeat. |
| `lab:apply` fails in Cloud Build | Run `make lab:apply` again. If it fails twice, run `make check:doctor` and check billing is linked. |
| A command says gcloud uses the wrong project | `gcloud config set project <their project>` and repeat the command. |
| `make check:doctor` warns the project belongs to an organization | Expect org policies to block the lab. Pair the participant with a neighbor. |
| A Terraform edit broke something (`terraform:plan` errors, or `CODIFY ERROR`) | `make lab:reset` restores the files and the lab to the start (0/6). Replay the rounds quickly by asking `/cloud-inspector` for each service. |
| agy is unavailable or out of quota | Follow on the projector. Every check and fix command is in `.agents/skills/cloud-inspector/references/<service>.md`; `make lab:score` works without agy. |
| agy proposes a command that is not in the reference file | Answer "no", and ask it to follow the `/cloud-inspector` skill. |
| Running out of time | Do round 4 as a facilitator demo on the projector and let participants finish it at home before `make lab:destroy`. |
| Someone uploads something inappropriate | Delete it as `ayu` on the Admin page. The portal is public during the session; the lab is destroyed the same day. |
| Someone asks "isn't the app the real problem?" | Show [app-security.md](app-security.md): every way in is through the cloud setup. Facilitator-only: the one way past the app's sign-in is a login cookie forged with a leaked signing key, which needs the robot's key (IAM-2) plus its project-wide secret access (SM-1); don't reveal this before round 3. |
| Someone forgets or projects the lab passwords | `make lab:passwords` prints them again. If they were projected, ask the owner to rotate them (see `app/README.md`, "Rotating passwords"). |
| Participant is on Windows without WSL | Don't install WSL during the session. Send them to the README section "Windows without WSL (PowerShell)": they run every `make <command>` as `.\lab.ps1 <command>` (`-Id` for `ID=`), starting with `.\lab.ps1 check:doctor`. agy uses `.\lab.ps1` by itself when `make` is missing. |
| Participant cannot finish the pre-work on the day | Pair them with a neighbor. Do not try to fix billing during the session. |

## After the session

- Make sure everyone ran `make lab:destroy`.
- Remind participants they can delete the whole project: `gcloud projects delete <project>`.
