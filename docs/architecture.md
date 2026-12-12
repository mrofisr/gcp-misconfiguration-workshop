# HimaDocs architecture: from your laptop to Google Cloud

HimaDocs is a document portal for a (fictional) student organization: members sign in, browse proposals and budgets, preview and download files, and editors upload or delete them. The same app runs on your laptop and in Google Cloud. Only the pieces around it change.

Cloud words are explained in the [README glossary](../README.md#glossary).

## On your laptop (`make dev:up`)

```
  browser
     |
     | http://localhost:8080
     v
 +-----------------------------+        +------------------------------+
 | portal container            |        | storage container            |
 | (built from app/)           | -----> | Cloud Storage emulator       |
 | APP_ENV=development         |        | bucket "local-docs"          |
 | dev-only session key        |        | preloaded from seed/         |
 +-----------------------------+        +------------------------------+
```

## In Google Cloud (`make lab:apply`)

```
  browser (anyone on the internet)
     |
     | https://doc-portal-....run.app
     v
 +----------------------------------+
 | Cloud Run: service "doc-portal"  |   runs as the robot
 |   container from the image ------+-----------------------------+
 +----------------------------------+                             |
     |  pulls image        | reads SESSION_KEY and            |
     |                     | PORTAL_ACCOUNTS at start             |
     v                     v                                      v
 +------------------+  +-----------------------------+  +---------------------------+
 | Artifact Registry|  | Secret Manager              |  | Service account (robot)   |
 | repo "doc-portal"|  | "doc-portal-session-key"    |  | "doc-portal-app"          |
 |                  |  | "doc-portal-accounts"       |  |                           |
 +------------------+  +-----------------------------+  +---------------------------+
     ^                                                            |
     | pushes image                                               | reads/writes documents
 +------------------+                                             v
 | Cloud Build      |                                +-----------------------------+
 | (build robot)    |                                | Cloud Storage bucket        |
 +------------------+                                | "<project>-doc-portal-docs" |
                                                     +-----------------------------+
```

## Laptop vs cloud

| On your laptop | In Google Cloud | The portal uses it to... |
|---|---|---|
| `portal` container | **Cloud Run** | ...run: Cloud Run starts the container when someone visits, gives it a web address, and scales to zero when nobody does. |
| `storage` emulator | **Cloud Storage** | ...keep every document: each uploaded file becomes an object in the documents bucket. |
| fixed dev-only key and dev passwords | **Secret Manager** | ...keep two secrets in a vault, which Cloud Run hands to the portal at start: the key that signs login cookies, so nobody can fake being `ayu`, and the accounts (bcrypt password hashes, never the passwords). Terraform generates a password per lab; `make lab:passwords` shows it. |
| image built by Docker | **Artifact Registry** | ...store the packed app (container image) that Cloud Run pulls and runs. Cloud Build builds and pushes it. |
| nothing (the emulator needs no sign-in) | **Service account (robot)** | ...prove who it is to Google Cloud. The robot's roles decide what the portal can touch: here, one bucket and two secrets. |

## Find the problems

The lab's cloud setup hides a few security problems across these services. Finding them is the workshop: start agy in the repository folder and inspect one service at a time with `/cloud-inspector`. The prompt for each service is in the [skill README](../.agents/skills/cloud-inspector/README.md#solve-one-problem-area-at-a-time). For every service, ask yourself "should this be reachable by that many people?", not just "is it reachable?".
