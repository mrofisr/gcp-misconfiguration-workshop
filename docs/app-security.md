# The portal's own security

The workshop is about cloud setup, so the portal itself is built to have no weakness of its own. This page lists the controls the app ships with and the test or command that proves each one. Every test is in `app/` and runs with `make app:test`.

If you find a way into the documents that goes through the app's code, not through the cloud setup, that is a bug in the workshop: please tell the facilitator.

| Area | What holds | Where | Proof |
|---|---|---|---|
| Sign-in | Username and password. Passwords are stored only as salted bcrypt hashes (cost 10 or more). | `internal/auth/accounts.go` | `TestParseAccounts`, `TestAuthenticate` |
| Sign-in | An unknown username and a wrong password get the same status, the same message and one full hash comparison each, so the page never reveals which accounts exist. | `Accounts.Authenticate`, `handleLoginSubmit` | `TestAuthenticate`, `TestSignInFailures` |
| Sign-in | After 5 failures for one username from one browser or network within 15 minutes, further attempts get HTTP 429, even with the right password. Other clients are unaffected. A browser counts apart from its network only for the account that signed in on it, and one client can try at most 20 usernames per window, so flooding the throttle neither unlocks an account nor locks out anyone else. | `internal/auth/throttle.go` | `TestThrottle`, `TestThrottleFloodStaysWithTheFlooder`, `TestClientKey`, `TestSignInThrottle` |
| Sign-in | Lab passwords are 24 random characters, generated per lab by Terraform and never stored in plain text in the cloud. Guessing one is not practical, so the throttle is a second layer. | `terraform/accounts.tf` | `terraform validate`; `make lab:passwords` |
| Sign-in | After signing in you return only to a page on the portal: `next` must be a local path. | `auth.SafeNext` | `TestSafeNext`, `TestSignInReturnsToTheRequestedPage` |
| Sign-in | The portal refuses to start with missing or malformed accounts, including a plain password where a hash belongs. | `config.Load`, `auth.ParseAccounts` | `TestLoad`, `TestParseAccounts` |
| Sessions | The login cookie is signed with HMAC-SHA256, `HttpOnly`, `SameSite=Lax`, `Secure` over HTTPS, and expires after 8 hours. An edited cookie or one signed with another key is refused. | `internal/auth/auth.go` | `TestSessionRejectsTamperingAndOtherKeys`, `TestSessionExpires`, `TestCookieFlags`, `TestForgedCookieIsSignedOut` |
| Sessions | A cookie stops working when its account is removed or its role changes. | `Sessions.Decode` | `TestSessionFollowsCurrentAccounts` |
| Sessions | A cookie is issued only after a successful sign-in, so a visitor cannot plant one in advance (no session fixation). | `handleLoginSubmit` | `TestSignInFailures` (no cookie on failure), `TestSignInAndOut` |
| Cross-site requests | Requests from other sites that change something (sign-in, sign-out, upload, delete) get HTTP 403. | `http.NewCrossOriginProtection` in `portal.go` | `TestCrossSiteStateChangesAreBlocked`, `TestAppSecurityPass` |
| Script injection | All pages are built with Go's `html/template`, which escapes every value. A Content-Security-Policy allows only the portal's own scripts and styles: no inline code and no `eval`. | `middleware.go`, `templates/` | `TestSecurityHeadersAndSelfHostedAssets`, `TestRenderedMarkupIsCSPSafe` |
| Uploads | Uploads are limited to 10 MiB. Unsafe names (a `..` segment, a leading `/`, a backslash, control characters, over 1024 bytes) get HTTP 400 before storage is contacted. | `handleUpload`, `storage.Validate` | `TestUploadWriteAndOversize`, `TestUnsafeNamesNeverReachStorage`, `TestValidate` |
| Downloads | Every download is an attachment with `X-Content-Type-Options: nosniff`, so a stored file is never opened as a page on the portal. | `handleDownload` | `TestDownloadIsAttachment`, `TestAppSecurityPass` |
| Previews | Text, CSV and code previews are escaped text. Images are shown only when their bytes are a PNG, JPEG, GIF or WebP; an uploaded SVG or HTML file is shown as text and never runs. | `handleFile`, `previewImage` | `TestTextPreviewLines`, `TestCSVPreview`, `TestImagePreview`, `TestAppSecurityPass` |
| Roles | Only editors can upload or delete; viewers get HTTP 403 and never see the controls. | `auth.RequireRole` | `TestRequireRole`, `TestViewerIsReadOnly`, `TestAppSecurityPass` |
| Signed-out visitors | They reach only the sign-in page, `/health` and the static files. None of them shows the bucket, a document name or an account name. | `auth.RequireUser`, `login.html` | `TestSignedOutVisitorsAreSentToSignIn`, `TestSignInPageCredentials`, `TestHealthRevealsNothing` |
| Secrets in the app | The image holds only the portal binary (distroless, non-root): no key file and no password. The cookie key and the accounts arrive as settings when the container starts. Logs never contain cookies, passwords, keys or query strings, and a failed sign-in logs the username only when it is a real account (people sometimes type a password into the username box). | `Dockerfile`, `handlers.go`, `middleware.go` | `TestRequestLogLine`, `TestSignInFailures`, `TestAdminHidesServiceAccount` |

## What the app relies on

The app trusts the place it runs to keep two things private: the key that signs login cookies and the account settings. Anyone who holds the signing key can make a valid login cookie without a password; that is true of every app that signs its sessions. Keeping those values private is the cloud setup's job, not the code's.
