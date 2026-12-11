resource "google_service_account" "node" {
  project      = data.google_project.target.project_id
  account_id   = "wslab-gke-node"
  display_name = "WSLAB GKE node (logging, metrics, image pull only)"
}

resource "google_project_iam_member" "node" {
  for_each = toset([
    "roles/logging.logWriter",
    "roles/monitoring.metricWriter",
    "roles/monitoring.viewer",
    "roles/stackdriver.resourceMetadata.writer",
  ])

  project = data.google_project.target.project_id
  role    = each.value
  member  = google_service_account.node.member
}

resource "google_container_cluster" "study" {
  project  = data.google_project.target.project_id
  name     = "wslab-study"
  location = var.zone

  # The default pool is removed right after creation. Its single bootstrap
  # node is the only accepted transient beyond the fixed envelope; it is
  # recorded in the apply evidence (ADR-0015).
  remove_default_node_pool = true
  initial_node_count       = 1

  node_config {
    machine_type    = "e2-small"
    disk_size_gb    = 20
    disk_type       = "pd-balanced"
    service_account = google_service_account.node.email
    oauth_scopes    = ["https://www.googleapis.com/auth/cloud-platform"]
  }

  network         = google_compute_network.study.id
  subnetwork      = google_compute_subnetwork.gke.id
  networking_mode = "VPC_NATIVE"

  ip_allocation_policy {
    cluster_secondary_range_name  = "wslab-pods"
    services_secondary_range_name = "wslab-services"
  }

  private_cluster_config {
    enable_private_nodes = true
  }

  # Administration goes through the DNS-based endpoint with IAM; the IP
  # endpoint has no public authorized network.
  control_plane_endpoints_config {
    dns_endpoint_config {
      allow_external_traffic = true
    }
  }

  master_authorized_networks_config {
    gcp_public_cidrs_access_enabled = false
  }

  release_channel {
    channel = "REGULAR"
  }

  workload_identity_config {
    workload_pool = local.workload_pool
  }

  datapath_provider = "ADVANCED_DATAPATH"

  gateway_api_config {
    channel = "CHANNEL_STANDARD"
  }

  addons_config {
    http_load_balancing {
      disabled = false
    }
    gce_persistent_disk_csi_driver_config {
      enabled = true
    }
    horizontal_pod_autoscaling {
      disabled = false
    }
  }

  logging_config {
    enable_components = ["SYSTEM_COMPONENTS"]
  }

  monitoring_config {
    enable_components = ["SYSTEM_COMPONENTS"]
    managed_prometheus {
      enabled = false
    }
  }

  cluster_autoscaling {
    enabled = false
  }

  resource_labels = local.labels

  # Disposal flips this only through the guarded destroy-study path.
  deletion_protection = var.cluster_deletion_protection

  depends_on = [google_project_iam_member.node]

  lifecycle {
    ignore_changes = [node_config, initial_node_count]
  }
}

resource "google_container_node_pool" "fixed" {
  project  = data.google_project.target.project_id
  name     = "wslab-fixed"
  cluster  = google_container_cluster.study.id
  location = var.zone

  # Exactly one node; no autoscaling block on purpose.
  node_count = 1
  version    = var.node_kubernetes_version == "" ? null : var.node_kubernetes_version

  management {
    auto_repair  = true
    auto_upgrade = true
  }

  upgrade_settings {
    strategy        = "SURGE"
    max_surge       = 0
    max_unavailable = 1
  }

  node_config {
    machine_type    = "e2-standard-8"
    disk_size_gb    = 50
    disk_type       = "pd-balanced"
    image_type      = "COS_CONTAINERD"
    service_account = google_service_account.node.email
    oauth_scopes    = ["https://www.googleapis.com/auth/cloud-platform"]
    resource_labels = local.labels
    labels = {
      "wslab.dev/pool" = "fixed"
    }

    workload_metadata_config {
      mode = "GKE_METADATA"
    }

    shielded_instance_config {
      enable_secure_boot          = true
      enable_integrity_monitoring = true
    }
  }
}
