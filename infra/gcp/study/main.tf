locals {
  labels = {
    study       = "rdv2"
    owner       = "rdv2-lab"
    owner-token = var.study_owner_token
    managed-by  = "opentofu"
  }

  # Positive target identification: the plan fails before any change when
  # the credentials resolve to a project whose number differs from the lock.
  workload_pool = "${var.project_id}.svc.id.goog"
}

data "google_project" "target" {
  project_id = var.project_id

  lifecycle {
    postcondition {
      condition     = self.number == var.project_number
      error_message = "Target project number mismatch: refusing to plan against an unverified project."
    }
  }
}

# Additive API enablement. Never disabled on destroy: other consumers of the
# pre-existing project may depend on them (ADR-0015).
resource "google_project_service" "required" {
  for_each = toset([
    "aiplatform.googleapis.com",
    "artifactregistry.googleapis.com",
    "certificatemanager.googleapis.com",
    "cloudresourcemanager.googleapis.com",
    "compute.googleapis.com",
    "container.googleapis.com",
    "dns.googleapis.com",
    "iam.googleapis.com",
    "iamcredentials.googleapis.com",
    "iap.googleapis.com",
    "logging.googleapis.com",
    "monitoring.googleapis.com",
    "networkservices.googleapis.com",
    "secretmanager.googleapis.com",
    "serviceusage.googleapis.com",
    "storage.googleapis.com",
    "sts.googleapis.com",
  ])

  project            = data.google_project.target.project_id
  service            = each.value
  disable_on_destroy = false
}
