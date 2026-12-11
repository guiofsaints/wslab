# Secret containers only. Values are added out of band by
# ops/gcp/secrets-init.sh (stdin, never shell arguments, never OpenTofu state).
locals {
  platform_secrets = toset([
    "wslab-platform-keycloak-bootstrap-admin",
    "wslab-platform-keycloak-db",
    "wslab-platform-argocd-oidc",
    "wslab-platform-grafana-oauth",
    "wslab-platform-grafana-admin",
    "wslab-platform-temporal-ui-oidc",
    "wslab-platform-iap-oauth",
    "wslab-main-workflow-superuser",
    "wslab-main-workflow-schema",
    "wslab-main-workflow-runtime",
    # Main application environment (WSLAB-P08): its PostgreSQL 18, the
    # application and identity principals, the KEDA scaler principal,
    # Keycloak's bootstrap client and the private entry's TLS leaf (issued
    # by the operator-held internal CA; the CA key never reaches GCP).
    "wslab-main-postgres-superuser-password",
    "wslab-main-app-runtime-password",
    "wslab-main-migrator-password",
    "wslab-main-keda-scaler-password",
    "wslab-main-identity-db-password",
    "wslab-main-keycloak-bootstrap-secret",
    "wslab-main-entry-tls-crt",
    "wslab-main-entry-tls-key",
  ])
  # Synthetic secrets for the ESO positive/negative probe (P07-A10).
  probe_secrets = toset(["wslab-probe-a-synthetic", "wslab-probe-b-synthetic"])
}

resource "google_secret_manager_secret" "platform" {
  for_each  = setunion(local.platform_secrets, local.probe_secrets)
  project   = data.google_project.target.project_id
  secret_id = each.value

  replication {
    user_managed {
      replicas {
        location = var.region
      }
    }
  }

  depends_on = [google_project_service.required]
}

# Each secret is readable only by the namespaces that consume it.
locals {
  secret_readers = {
    "wslab-platform-keycloak-bootstrap-admin" = ["wslab-platform"]
    "wslab-platform-keycloak-db"              = ["wslab-platform"]
    "wslab-platform-argocd-oidc"              = ["wslab-platform", "argocd"]
    "wslab-platform-grafana-oauth"            = ["wslab-platform", "wslab-observability"]
    "wslab-platform-grafana-admin"            = ["wslab-observability"]
    "wslab-platform-temporal-ui-oidc"         = ["wslab-platform"]
    "wslab-platform-iap-oauth"                = ["wslab-platform"]
    "wslab-main-workflow-superuser"           = ["wslab-main"]
    "wslab-main-workflow-schema"              = ["wslab-main"]
    "wslab-main-workflow-runtime"             = ["wslab-main"]
    "wslab-main-postgres-superuser-password"  = ["wslab-main"]
    "wslab-main-app-runtime-password"         = ["wslab-main"]
    "wslab-main-migrator-password"            = ["wslab-main"]
    "wslab-main-keda-scaler-password"         = ["wslab-main"]
    "wslab-main-identity-db-password"         = ["wslab-main"]
    "wslab-main-keycloak-bootstrap-secret"    = ["wslab-main"]
    "wslab-main-entry-tls-crt"                = ["wslab-main"]
    "wslab-main-entry-tls-key"                = ["wslab-main"]
  }
  secret_grants = merge([
    for secret, namespaces in local.secret_readers : {
      for ns in namespaces : "${secret}/${ns}" => { secret = secret, ns = ns }
    }
  ]...)
}

resource "google_secret_manager_secret_iam_member" "platform_reader" {
  for_each  = local.secret_grants
  project   = data.google_project.target.project_id
  secret_id = google_secret_manager_secret.platform[each.value.secret].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "${local.ksa_principal_prefix}/ns/${each.value.ns}/sa/wslab-secrets"

  # The GKE workload identity pool (<project>.svc.id.goog) exists only once
  # the cluster with Workload Identity enabled exists.
  depends_on = [google_container_cluster.study]
}

# Probe A may read only its own synthetic secret; probe B's grant does not
# exist on purpose, so reading it from probe A must fail.
resource "google_secret_manager_secret_iam_member" "probe_a" {
  project   = data.google_project.target.project_id
  secret_id = google_secret_manager_secret.platform["wslab-probe-a-synthetic"].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = local.probe_secrets_principal

  # The GKE workload identity pool (<project>.svc.id.goog) exists only once
  # the cluster with Workload Identity enabled exists.
  depends_on = [google_container_cluster.study]
}
