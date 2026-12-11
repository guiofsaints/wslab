# Private Docker repository for the four WSLAB images (api, web, entry, worker).
# Tags are immutable; release references are digests. Cleanup stays in
# dry-run until its real results have been inspected (P07-A26).
resource "google_artifact_registry_repository" "images" {
  project       = data.google_project.target.project_id
  location      = var.region
  repository_id = "wslab"
  description   = "WSLAB study images (private)"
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

  # Delete: preview builds and untagged versions older than 14 days. The
  # policies stay a dry run (cleanup_policy_dry_run) until the dry-run result
  # of the first published candidate shows that no manifest referenced by a
  # kept `main-` index (image, provenance, SBOM) is listed for deletion.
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

# Branch preview images (WSLAB-P08, ADR-0015 A5): a separate repository, so
# the preview publisher can never write a main candidate and a preview image
# is never promotion-eligible. Only the node pulls from it. Cleanup stays a
# dry run like the main repository.
resource "google_artifact_registry_repository" "previews" {
  project       = data.google_project.target.project_id
  location      = var.region
  repository_id = "wslab-preview"
  description   = "WSLAB study branch preview images (private, never promoted)"
  format        = "DOCKER"

  docker_config {
    immutable_tags = true
  }

  cleanup_policy_dry_run = true

  cleanup_policies {
    id     = "delete-old-previews"
    action = "DELETE"
    condition {
      tag_state  = "ANY"
      older_than = "604800s"
    }
  }

  depends_on = [google_project_service.required]
}

resource "google_artifact_registry_repository_iam_member" "preview_node_reader" {
  project    = google_artifact_registry_repository.previews.project
  location   = google_artifact_registry_repository.previews.location
  repository = google_artifact_registry_repository.previews.name
  role       = "roles/artifactregistry.reader"
  member     = google_service_account.node.member
}
