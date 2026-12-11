# --- GitHub Actions publisher (CI trust plane) -------------------------------
# Only the main-branch publish workflow of the exact repository/owner IDs can
# exchange a token, and the federated principal may only write to the WSLAB
# repository. No service-account key exists (org policy forbids them too).
resource "google_iam_workload_identity_pool" "github" {
  project                   = data.google_project.target.project_id
  workload_identity_pool_id = "wslab-github"
  display_name              = "WSLAB GitHub Actions"
  description               = "WSLAB study: GitHub OIDC for repository github:${var.repository_id} only"

  depends_on = [google_project_service.required]
}

resource "google_iam_workload_identity_pool_provider" "github" {
  project                            = data.google_project.target.project_id
  workload_identity_pool_id          = google_iam_workload_identity_pool.github.workload_identity_pool_id
  workload_identity_pool_provider_id = "wslab"
  display_name                       = "wslab publish"

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }

  attribute_mapping = {
    "google.subject"                = "assertion.sub"
    "attribute.repository_id"       = "assertion.repository_id"
    "attribute.repository_owner_id" = "assertion.repository_owner_id"
    "attribute.ref"                 = "assertion.ref"
    "attribute.event_name"          = "assertion.event_name"
    "attribute.workflow_ref"        = "assertion.workflow_ref"
  }

  attribute_condition = join(" && ", [
    "assertion.repository_id == '${var.repository_id}'",
    "assertion.repository_owner_id == '${var.repository_owner_id}'",
    "assertion.ref == 'refs/heads/main'",
    "assertion.event_name in ['push', 'workflow_dispatch']",
    "assertion.workflow_ref == '${var.repository}/.github/workflows/publish-candidate.yml@refs/heads/main'",
  ])
}

resource "google_artifact_registry_repository_iam_member" "ci_writer" {
  project    = google_artifact_registry_repository.images.project
  location   = google_artifact_registry_repository.images.location
  repository = google_artifact_registry_repository.images.name
  role       = "roles/artifactregistry.writer"
  member     = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github.name}/attribute.repository_id/${var.repository_id}"
}

# --- Branch preview publisher (WSLAB-P08, ADR-0015 A5) --------------------
# A separate pool: a principalSet grant names a pool, so a token of the main
# publisher can never act as the preview publisher and the reverse. Only the
# publish-preview workflow as defined on main, started by workflow_dispatch,
# is accepted; it builds the requested same-repository branch commit without
# credentials and pushes it only to the wslab-preview repository.
resource "google_iam_workload_identity_pool" "github_preview" {
  project                   = data.google_project.target.project_id
  workload_identity_pool_id = "wslab-github-preview"
  display_name              = "WSLAB GitHub preview"
  description               = "WSLAB study: branch preview publication for repository github:${var.repository_id} only"

  depends_on = [google_project_service.required]
}

resource "google_iam_workload_identity_pool_provider" "github_preview" {
  project                            = data.google_project.target.project_id
  workload_identity_pool_id          = google_iam_workload_identity_pool.github_preview.workload_identity_pool_id
  workload_identity_pool_provider_id = "wslab-preview"
  display_name                       = "wslab preview publish"

  oidc {
    issuer_uri = "https://token.actions.githubusercontent.com"
  }

  attribute_mapping = {
    "google.subject"                = "assertion.sub"
    "attribute.repository_id"       = "assertion.repository_id"
    "attribute.repository_owner_id" = "assertion.repository_owner_id"
    "attribute.ref"                 = "assertion.ref"
    "attribute.event_name"          = "assertion.event_name"
    "attribute.workflow_ref"        = "assertion.workflow_ref"
  }

  attribute_condition = join(" && ", [
    "assertion.repository_id == '${var.repository_id}'",
    "assertion.repository_owner_id == '${var.repository_owner_id}'",
    "assertion.ref == 'refs/heads/main'",
    "assertion.event_name == 'workflow_dispatch'",
    "assertion.workflow_ref == '${var.repository}/.github/workflows/publish-preview.yml@refs/heads/main'",
  ])
}

resource "google_artifact_registry_repository_iam_member" "preview_writer" {
  project    = google_artifact_registry_repository.previews.project
  location   = google_artifact_registry_repository.previews.location
  repository = google_artifact_registry_repository.previews.name
  role       = "roles/artifactregistry.writer"
  member     = "principalSet://iam.googleapis.com/${google_iam_workload_identity_pool.github_preview.name}/attribute.repository_id/${var.repository_id}"
}

# --- GKE runtime trust plane --------------------------------------------------
# Kubernetes service accounts are addressed directly as federated principals
# (no Google service account, no key). Each grant names one namespace/KSA.
locals {
  ksa_principal_prefix = "principal://iam.googleapis.com/projects/${var.project_number}/locations/global/workloadIdentityPools/${local.workload_pool}/subject"

  probe_secrets_principal = "${local.ksa_principal_prefix}/ns/wslab-probe-a/sa/wslab-secrets"
  main_backup_principal   = "${local.ksa_principal_prefix}/ns/wslab-main/sa/wslab-backup"
  main_worker_principal   = "${local.ksa_principal_prefix}/ns/wslab-main/sa/wslab-worker"
}

# Live Vertex AI inference (WSLAB-P08, owner card 2026-12-10, ADR-0015 A5):
# only main's worker identity may call models; preview, staging and every
# other identity have no grant. The study-wide live permit and the durable
# budgets bound what it may spend (ADR-0010).
resource "google_project_iam_member" "main_worker_vertex" {
  project = data.google_project.target.project_id
  role    = "roles/aiplatform.user"
  member  = local.main_worker_principal

  depends_on = [google_container_cluster.study]
}

# Main-only backup writer, limited to its prefix by an IAM condition.
resource "google_storage_bucket_iam_member" "main_backup_writer" {
  bucket = google_storage_bucket.backups.name
  role   = "roles/storage.objectUser"
  member = local.main_backup_principal

  condition {
    title       = "wslab-main-prefix-only"
    description = "Objects under backups/main/ only"
    expression  = "resource.name.startsWith('projects/_/buckets/${google_storage_bucket.backups.name}/objects/backups/main/')"
  }

  # The GKE workload identity pool (<project>.svc.id.goog) exists only once
  # the cluster with Workload Identity enabled exists.
  depends_on = [google_container_cluster.study]
}
