# Turn on the Google APIs the lab uses. They stay on after `make lab:destroy`:
# turning an API off and on again is slow and gains nothing.
resource "google_project_service" "lab" {
  for_each = toset(local.apis)

  service            = each.value
  disable_on_destroy = false
}

# A freshly enabled API can take a minute before it accepts requests. Wait
# once, on the first apply, so the first apply succeeds without a retry.
resource "time_sleep" "apis_ready" {
  depends_on      = [google_project_service.lab]
  create_duration = "60s"
}
