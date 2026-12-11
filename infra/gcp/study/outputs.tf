output "project" {
  value = { id = data.google_project.target.project_id, number = data.google_project.target.number }
}

output "cluster" {
  value = {
    name         = google_container_cluster.study.name
    location     = google_container_cluster.study.location
    dns_endpoint = google_container_cluster.study.control_plane_endpoints_config[0].dns_endpoint_config[0].endpoint
  }
}

output "registry" {
  value = "${google_artifact_registry_repository.images.location}-docker.pkg.dev/${google_artifact_registry_repository.images.project}/${google_artifact_registry_repository.images.repository_id}"
}

output "edge_ip" {
  value = google_compute_global_address.edge.address
}

output "delegation_name_servers" {
  description = "NS values to create for 'wslab' in the parent zone (manual, recorded change)."
  value       = google_dns_managed_zone.study.name_servers
}

output "workload_identity_provider" {
  value = google_iam_workload_identity_pool_provider.github.name
}

output "backup_bucket" {
  value = google_storage_bucket.backups.name
}

output "certificate_map" {
  value = google_certificate_manager_certificate_map.edge.name
}

output "security_policy" {
  value = google_compute_security_policy.edge.name
}

output "ssl_policy" {
  value = google_compute_ssl_policy.edge.name
}

output "preview_workload_identity_provider" {
  value = google_iam_workload_identity_pool_provider.github_preview.name
}

output "preview_registry" {
  value = "${google_artifact_registry_repository.previews.location}-docker.pkg.dev/${google_artifact_registry_repository.previews.project}/${google_artifact_registry_repository.previews.repository_id}"
}
