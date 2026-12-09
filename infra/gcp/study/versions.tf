# RDV2 cloud study foundation (RDV2-WS-P07, ADR-0015). OpenTofu owns cloud
# primitives only; Argo CD owns cluster desired state (ADR-0012).
terraform {
  required_version = "= 1.13.11"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "= 8.12.0"
    }
  }

  # Bucket and prefix come from target.lock.json through
  # ops/gcp/infra.sh (-backend-config); the bucket is created by
  # infra/bootstrap/bootstrap.sh before init.
  backend "gcs" {}
}

provider "google" {
  project = var.project_id
  region  = var.region
  zone    = var.zone

  default_labels = local.labels

  # Resource-level project arguments are explicit everywhere; this
  # attribute stops provider-side quota/billing project inference.
  user_project_override = true
  billing_project       = var.project_id
}
