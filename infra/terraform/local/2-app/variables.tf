variable "cluster_name" {
  description = "Name of the kind cluster 1-cluster created"
  type        = string
  default     = "chat"
}

variable "image" {
  description = "Image of the service, already loaded into the cluster"
  type        = string
}

variable "mongodb_image" {
  description = "Image of MongoDB, already loaded into the cluster"
  type        = string
}

variable "labels" {
  description = "Labels on every Kubernetes resource, to filter them by"
  type        = map(string)
  default     = { Project = "chat" }
}

# The defaults below are for the throwaway local cluster only.
variable "mongodb_root_password" {
  description = "Password of the MongoDB root user"
  type        = string
  default     = "local-root-password"
  sensitive   = true
}

variable "mongodb_password" {
  description = "Password of the MongoDB user of the service"
  type        = string
  default     = "local-password"
  sensitive   = true
}

variable "mongodb_key" {
  description = "Key the replica set members authenticate each other with"
  type        = string
  default     = "localonlykey"
  sensitive   = true
}

variable "in_flight_per_pod" {
  description = "Requests in flight one pod should handle; the autoscaler adds pods above it"
  type        = number
  default     = 20

  validation {
    condition     = var.in_flight_per_pod > 0
    error_message = "in_flight_per_pod must be above 0."
  }
}

variable "environment" {
  description = "Extra environment variables of the service, such as LLM_FAILURE_RATE for a drill"
  type        = map(string)
  default     = {}
}
