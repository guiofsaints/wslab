# Backups and retained evidence; separate from the OpenTofu state bucket
# (created by infra/bootstrap/bootstrap.sh) and from each other's identities.
resource "google_storage_bucket" "backups" {
  project                     = data.google_project.target.project_id
  name                        = "wslab-${var.project_number}-backups"
  location                    = var.region
  storage_class               = "STANDARD"
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  force_destroy               = false

  versioning {
    enabled = true
  }

  soft_delete_policy {
    retention_duration_seconds = 604800
  }

  # Finite retention: backups and evidence expire after 90 days (2160h, the
  # evidence floor of ADR-0013). The admission ledger under control/ is
  # never aged out (a lost ledger would drop main's reservation); its
  # superseded versions expire with the noncurrent rule below.
  lifecycle_rule {
    condition {
      age            = 90
      matches_prefix = ["backups/", "evidence/"]
    }
    action {
      type = "Delete"
    }
  }

  lifecycle_rule {
    condition {
      days_since_noncurrent_time = 7
    }
    action {
      type = "Delete"
    }
  }

  depends_on = [google_project_service.required]
}
