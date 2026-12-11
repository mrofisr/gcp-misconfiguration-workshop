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
     |  pulls image        | reads SESSION_KEY at start           |
     v                     v                                      v
 +------------------+  +-----------------------------+  +---------------------------+
 | Artifact Registry|  | Secret Manager              |  | Service account (robot)   |
 | repo "doc-portal"|  | "doc-portal-session-key"    |  | "doc-portal-app"          |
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
| fixed dev-only key | **Secret Manager** | ...sign login cookies so nobody can fake being `ayu`: the key is kept in a vault, and Cloud Run hands it to the portal at start. |
| image built by Docker | **Artifact Registry** | ...store the packed app (container image) that Cloud Run pulls and runs. Cloud Build builds and pushes it. |
| nothing (the emulator needs no sign-in) | **Service account (robot)** | ...prove who it is to Google Cloud. The robot's roles decide what the portal can touch: here, one bucket and one secret. |

## Where the six mistakes are

| ID | Service | Mistake |
|---|---|---|
| GCS-1 | Cloud Storage | The documents bucket is readable by anyone on the internet |
| GCS-2 | Cloud Storage | Public access prevention (the safety lock) is off |
| IAM-1 | IAM | The portal's robot is Owner of the whole project |
| IAM-2 | IAM | The robot has a downloadable key that never expires |
| SM-1 | Secret Manager | Any Google account can read the session key |
| AR-1 | Artifact Registry | Anyone can download the portal's container image |

Cloud Run being public (RUN-0) is **not** a mistake: the portal is a website. The question is always "should this be public?", not just "is it public?".
