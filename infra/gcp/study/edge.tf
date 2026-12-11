# --- Delegated DNS zone ----------------------------------------------------------
# The parent zone (tmp.site) is NOT managed here. Its only change is the NS
# delegation for "wslab", made at the authoritative provider and recorded in
# the DNS change log (outputs.delegation_name_servers).
resource "google_dns_managed_zone" "study" {
  project     = data.google_project.target.project_id
  name        = "wslab-tmp-site"
  dns_name    = "${var.dns_zone}."
  description = "WSLAB study delegated child zone"
  visibility  = "public"

  dnssec_config {
    state = "off"
  }

  depends_on = [google_project_service.required]
}

resource "google_compute_global_address" "edge" {
  project      = data.google_project.target.project_id
  name         = "wslab-edge-ip"
  address_type = "EXTERNAL"
  ip_version   = "IPV4"

  depends_on = [google_project_service.required]
}

# Deliberate wildcard inside the owned zone only: every one-label host points
# at the single Gateway, which routes exact hosts and answers 404 otherwise.
resource "google_dns_record_set" "wildcard" {
  project      = data.google_project.target.project_id
  managed_zone = google_dns_managed_zone.study.name
  name         = "*.${var.dns_zone}."
  type         = "A"
  ttl          = 300
  rrdatas      = [google_compute_global_address.edge.address]
}

resource "google_dns_record_set" "caa" {
  project      = data.google_project.target.project_id
  managed_zone = google_dns_managed_zone.study.name
  name         = "${var.dns_zone}."
  type         = "CAA"
  ttl          = 3600
  rrdatas      = ["0 issue \"pki.goog\"", "0 issuewild \"pki.goog\""]
}

# --- Public certificate (Google-managed, DNS-authorized) ------------------------
resource "google_certificate_manager_dns_authorization" "study" {
  project     = data.google_project.target.project_id
  name        = "wslab-dns-auth"
  location    = "global"
  domain      = var.dns_zone
  description = "WSLAB study wildcard authorization"

  depends_on = [google_project_service.required]
}

resource "google_dns_record_set" "acme" {
  project      = data.google_project.target.project_id
  managed_zone = google_dns_managed_zone.study.name
  name         = google_certificate_manager_dns_authorization.study.dns_resource_record[0].name
  type         = google_certificate_manager_dns_authorization.study.dns_resource_record[0].type
  ttl          = 300
  rrdatas      = [google_certificate_manager_dns_authorization.study.dns_resource_record[0].data]
}

resource "google_certificate_manager_certificate" "wildcard" {
  project     = data.google_project.target.project_id
  name        = "wslab-wildcard"
  location    = "global"
  description = "wslab.tmp.site and one-label descendants"

  managed {
    domains            = [var.dns_zone, "*.${var.dns_zone}"]
    dns_authorizations = [google_certificate_manager_dns_authorization.study.id]
  }
}

resource "google_certificate_manager_certificate_map" "edge" {
  project     = data.google_project.target.project_id
  name        = "wslab-edge"
  description = "Certificate map referenced by the WSLAB Gateway"

  depends_on = [google_project_service.required]
}

resource "google_certificate_manager_certificate_map_entry" "wildcard" {
  project      = data.google_project.target.project_id
  name         = "wslab-wildcard"
  map          = google_certificate_manager_certificate_map.edge.name
  certificates = [google_certificate_manager_certificate.wildcard.id]
  hostname     = "*.${var.dns_zone}"
}

resource "google_certificate_manager_certificate_map_entry" "primary" {
  project      = data.google_project.target.project_id
  name         = "wslab-primary"
  map          = google_certificate_manager_certificate_map.edge.name
  certificates = [google_certificate_manager_certificate.wildcard.id]
  matcher      = "PRIMARY"
}

# --- Edge protection -----------------------------------------------------------
# Attached to backends by GCPBackendPolicy objects (platform manifests).
resource "google_compute_security_policy" "edge" {
  project     = data.google_project.target.project_id
  name        = "wslab-edge"
  description = "WSLAB study edge: login rate limit, body size"
  type        = "CLOUD_ARMOR"

  # Paths are matched lower-cased and percent-decoded, and by what they
  # contain, not by an exact suffix: a trailing slash or an encoded letter
  # must not step around a rule.

  # The tools exchange authorization codes at the public issuer, so all of
  # their token calls arrive from the cluster's one NAT address. Counted
  # with everyone else, a few forged callbacks per minute would ban that
  # address and stop every operator login. These calls carry a client
  # secret and an authorization code, never a password guess.
  rule {
    action      = "allow"
    priority    = 900
    description = "Token exchanges of the in-cluster tools (cluster NAT address)"
    match {
      expr {
        expression = "inIpRange(origin.ip, '${google_compute_address.nat.address}/32') && request.path.lower().urlDecode().matches('^/auth/realms/.*token')"
      }
    }
  }

  # Argo CD accepts Git webhooks without a secret; none is configured and
  # none is used, so the endpoint is closed at the edge.
  rule {
    action      = "deny(403)"
    priority    = 950
    description = "Argo CD webhook endpoint is not used"
    match {
      expr {
        expression = "request.headers['host'].lower() == 'argocd.${var.dns_zone}' && request.path.lower().urlDecode().startsWith('/api/webhook')"
      }
    }
  }

  rule {
    action      = "rate_based_ban"
    priority    = 1000
    description = "Bound login/token attempts per client IP"
    match {
      expr {
        # Two patterns, not one with a group: Cloud Armor refuses a capture
        # group in a rule ("Capture Groups are not allowed").
        expression = "request.path.lower().urlDecode().matches('^/auth/realms/.*login-actions') || request.path.lower().urlDecode().matches('^/auth/realms/.*token')"
      }
    }
    rate_limit_options {
      conform_action   = "allow"
      exceed_action    = "deny(429)"
      enforce_on_key   = "IP"
      ban_duration_sec = 600
      rate_limit_threshold {
        count        = 30
        interval_sec = 60
      }
    }
  }

  rule {
    # Cloud Armor deny actions accept only 403, 404 and 502.
    action      = "deny(403)"
    priority    = 2000
    description = "Reject declared bodies above 1 MiB"
    match {
      expr {
        expression = "int(request.headers['content-length']) > 1048576"
      }
    }
  }

  rule {
    action      = "allow"
    priority    = 2147483647
    description = "Default: routing and authorization are enforced by the Gateway and the tools"
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
  }

  depends_on = [google_project_service.required]
}

# IAP allowlist for the Keycloak admin host. IAP is off there by owner decision
# (ADR-0015 A1); the binding stays so that enabling it again is one manifest
# line. Granted at project level because
# the backend service is created by the Gateway controller with a generated
# name; the members are explicit individuals who already administer the
# project. Narrowing to the backend resource is a recorded residual (P07).
resource "google_project_iam_member" "iap_admin" {
  for_each = toset(var.iap_admin_members)
  project  = data.google_project.target.project_id
  role     = "roles/iap.httpsResourceAccessor"
  member   = each.value
}

resource "google_compute_ssl_policy" "edge" {
  project         = data.google_project.target.project_id
  name            = "wslab-edge-tls"
  description     = "WSLAB Gateway: TLS 1.2+, modern ciphers"
  profile         = "MODERN"
  min_tls_version = "TLS_1_2"

  depends_on = [google_project_service.required]
}
