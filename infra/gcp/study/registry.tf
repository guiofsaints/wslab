# Private Docker repository for the four RDV2 images (api, web, entry, worker).
# Tags are immutable; release references are digests. Cleanup stays in
# dry-run until its real results have been inspected (P07-A26).
resource "google_artifact_registry_repository" "images" {
  project       = data.google_project.target.project_id
  location      = var.region
  repository_id = "rdv2"
  description   = "RDV2 study images (private)"
  format        = "DOCKER"

  docker_config {
    immutable_tags = true
  }

  cleanup_policy_dry_run = true

  # Keep: anything tagged as a main candidate, a release or a rollback hold.
  cleanup_policies {
    id     = "keep-main-candidates"
    action = "KEEP"
    condition {
      tag_state    = "TAGGED"
      tag_prefixes = ["main-", "release-", "hold-"]
    }
  }

  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions {
      keep_count = 10
    }
  }

  # Delete: preview builds and untagged layers older than 14 days.
  cleanup_policies {
    id     = "delete-old-previews"
    action = "DELETE"
    condition {
      tag_state    = "TAGGED"
      tag_prefixes = ["preview-"]
      older_than   = "1209600s"
    }
  }

  cleanup_policies {
    id     = "delete-old-untagged"
    action = "DELETE"
    condition {
      tag_state  = "UNTAGGED"
      older_than = "1209600s"
    }
  }

  depends_on = [google_project_service.required]
}

resource "google_artifact_registry_repository_iam_member" "node_reader" {
  project    = google_artifact_registry_repository.images.project
  location   = google_artifact_registry_repository.images.location
  repository = google_artifact_registry_repository.images.name
  role       = "roles/artifactregistry.reader"
  member     = google_service_account.node.member
}
