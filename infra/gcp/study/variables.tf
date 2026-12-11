# Values are passed from target.lock.json by ops/gcp/infra.sh; there are no
# defaults for identity values so a missing lock fails instead of guessing.
variable "project_id" {
  type = string
}

variable "project_number" {
  type = string
}

variable "region" {
  type = string
}

variable "zone" {
  type = string
}

variable "study_owner_token" {
  type = string
  validation {
    condition     = can(regex("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$", var.study_owner_token))
    error_message = "study_owner_token must be the UUID recorded in target.lock.json."
  }
}

variable "repository_id" {
  description = "Numeric GitHub repository ID (repositoryKey without the github: prefix)."
  type        = string
}

variable "repository_owner_id" {
  type = string
}

variable "repository" {
  description = "owner/name, used only in the trusted workflow_ref condition."
  type        = string
}

variable "dns_zone" {
  description = "Delegated child zone, e.g. wslab.tmp.site (no trailing dot)."
  type        = string
}

variable "iap_admin_members" {
  description = "Explicit IAP allowlist for the Keycloak admin host (user:<email>)."
  type        = list(string)
  validation {
    condition     = length(var.iap_admin_members) > 0 && alltrue([for m in var.iap_admin_members : startswith(m, "user:")])
    error_message = "iap_admin_members must list individual user: principals only."
  }
}

variable "node_kubernetes_version" {
  description = "Exact GKE node version reviewed in the plan; empty = channel default at creation."
  type        = string
  default     = ""
}

variable "cluster_deletion_protection" {
  description = "Only ops/gcp/destroy.sh sets this to false, in the reviewed unprotect step of destroy-study."
  type        = bool
  default     = true
}
