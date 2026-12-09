# Dedicated network. Ranges are reserved for RDV2 only and must not overlap
# any pre-existing network of the project (preflight: none exists).
resource "google_compute_network" "study" {
  project                 = data.google_project.target.project_id
  name                    = "rdv2-vpc"
  auto_create_subnetworks = false
  routing_mode            = "REGIONAL"

  depends_on = [google_project_service.required]
}

resource "google_compute_subnetwork" "gke" {
  project                  = data.google_project.target.project_id
  name                     = "rdv2-gke-${var.region}"
  region                   = var.region
  network                  = google_compute_network.study.id
  ip_cidr_range            = "10.80.0.0/24"
  private_ip_google_access = true

  secondary_ip_range {
    range_name    = "rdv2-pods"
    ip_cidr_range = "10.84.0.0/20"
  }

  secondary_ip_range {
    range_name    = "rdv2-services"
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
  name    = "rdv2-router"
  region  = var.region
  network = google_compute_network.study.id
}

# One bounded NAT for the private node: registry, Git and model endpoints.
resource "google_compute_router_nat" "egress" {
  project                            = data.google_project.target.project_id
  name                               = "rdv2-nat"
  router                             = google_compute_router.nat.name
  region                             = var.region
  nat_ip_allocate_option             = "AUTO_ONLY"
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
