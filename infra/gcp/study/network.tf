# Dedicated network. Ranges are reserved for WSLAB only and must not overlap
# any pre-existing network of the project (preflight: none exists).
resource "google_compute_network" "study" {
  project                 = data.google_project.target.project_id
  name                    = "wslab-vpc"
  auto_create_subnetworks = false
  routing_mode            = "REGIONAL"

  depends_on = [google_project_service.required]
}

resource "google_compute_subnetwork" "gke" {
  project                  = data.google_project.target.project_id
  name                     = "wslab-gke-${var.region}"
  region                   = var.region
  network                  = google_compute_network.study.id
  ip_cidr_range            = "10.80.0.0/24"
  private_ip_google_access = true

  secondary_ip_range {
    range_name    = "wslab-pods"
    ip_cidr_range = "10.84.0.0/20"
  }

  secondary_ip_range {
    range_name    = "wslab-services"
    ip_cidr_range = "10.88.0.0/22"
  }

  log_config {
    aggregation_interval = "INTERVAL_10_MIN"
    flow_sampling        = 0.1
    metadata             = "EXCLUDE_ALL_METADATA"
  }
}

resource "google_compute_router" "nat" {
  project = data.google_project.target.project_id
  name    = "wslab-router"
  region  = var.region
  network = google_compute_network.study.id
}

# The cluster's only egress address. It is reserved, not automatic, so that
# the edge policy can tell the token exchanges of the in-cluster tools (which
# reach the public issuer through this address) from internet clients.
resource "google_compute_address" "nat" {
  project      = data.google_project.target.project_id
  name         = "wslab-nat-ip"
  region       = var.region
  address_type = "EXTERNAL"
  network_tier = "PREMIUM"
  description  = "WSLAB study: egress address of the private node (Cloud NAT)"
}

# One bounded NAT for the private node: registry, Git and model endpoints.
resource "google_compute_router_nat" "egress" {
  project                            = data.google_project.target.project_id
  name                               = "wslab-nat"
  router                             = google_compute_router.nat.name
  region                             = var.region
  nat_ip_allocate_option             = "MANUAL_ONLY"
  nat_ips                            = [google_compute_address.nat.self_link]
  source_subnetwork_ip_ranges_to_nat = "LIST_OF_SUBNETWORKS"

  subnetwork {
    name                    = google_compute_subnetwork.gke.id
    source_ip_ranges_to_nat = ["ALL_IP_RANGES"]
  }

  min_ports_per_vm = 1024

  log_config {
    enable = true
    filter = "ERRORS_ONLY"
  }
}
