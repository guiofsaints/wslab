# Secret containers only. Values are added out of band by
# ops/gcp/secrets-init.sh (stdin, never shell arguments, never OpenTofu state).
locals {
  platform_secrets = toset([
    "rdv2-platform-keycloak-bootstrap-admin",
    "rdv2-platform-keycloak-db",
    "rdv2-platform-argocd-oidc",
    "rdv2-platform-grafana-oauth",
    "rdv2-platform-grafana-admin",
    "rdv2-platform-temporal-ui-oidc",
    "rdv2-platform-iap-oauth",
    "rdv2-main-workflow-superuser",
    "rdv2-main-workflow-schema",
    "rdv2-main-workflow-runtime",
    # Main application environment (RDV2-WS-P08): its PostgreSQL 18, the
    # application and identity principals, the KEDA scaler principal,
    # Keycloak's bootstrap client and the private entry's TLS leaf (issued
    # by the operator-held internal CA; the CA key never reaches GCP).
    "rdv2-main-postgres-superuser-password",
    "rdv2-main-app-runtime-password",
    "rdv2-main-migrator-password",
    "rdv2-main-keda-scaler-password",
    "rdv2-main-identity-db-password",
    "rdv2-main-keycloak-bootstrap-secret",
    "rdv2-main-entry-tls-crt",
    "rdv2-main-entry-tls-key",
  ])
  # Synthetic secrets for the ESO positive/negative probe (P07-A10).
  probe_secrets = toset(["rdv2-probe-a-synthetic", "rdv2-probe-b-synthetic"])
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
    "rdv2-platform-keycloak-bootstrap-admin" = ["rdv2-platform"]
    "rdv2-platform-keycloak-db"              = ["rdv2-platform"]
    "rdv2-platform-argocd-oidc"              = ["rdv2-platform", "argocd"]
    "rdv2-platform-grafana-oauth"            = ["rdv2-platform", "rdv2-observability"]
    "rdv2-platform-grafana-admin"            = ["rdv2-observability"]
    "rdv2-platform-temporal-ui-oidc"         = ["rdv2-platform"]
    "rdv2-platform-iap-oauth"                = ["rdv2-platform"]
    "rdv2-main-workflow-superuser"           = ["rdv2-main"]
    "rdv2-main-workflow-schema"              = ["rdv2-main"]
    "rdv2-main-workflow-runtime"             = ["rdv2-main"]
    "rdv2-main-postgres-superuser-password"  = ["rdv2-main"]
    "rdv2-main-app-runtime-password"         = ["rdv2-main"]
    "rdv2-main-migrator-password"            = ["rdv2-main"]
    "rdv2-main-keda-scaler-password"         = ["rdv2-main"]
    "rdv2-main-identity-db-password"         = ["rdv2-main"]
    "rdv2-main-keycloak-bootstrap-secret"    = ["rdv2-main"]
    "rdv2-main-entry-tls-crt"                = ["rdv2-main"]
    "rdv2-main-entry-tls-key"                = ["rdv2-main"]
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
  member    = "${local.ksa_principal_prefix}/ns/${each.value.ns}/sa/rdv2-secrets"

  # The GKE workload identity pool (<project>.svc.id.goog) exists only once
  # the cluster with Workload Identity enabled exists.
  depends_on = [google_container_cluster.study]
}

# Probe A may read only its own synthetic secret; probe B's grant does not
# exist on purpose, so reading it from probe A must fail.
resource "google_secret_manager_secret_iam_member" "probe_a" {
  project   = data.google_project.target.project_id
  secret_id = google_secret_manager_secret.platform["rdv2-probe-a-synthetic"].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = local.probe_secrets_principal

  # The GKE workload identity pool (<project>.svc.id.goog) exists only once
  # the cluster with Workload Identity enabled exists.
  depends_on = [google_container_cluster.study]
}
