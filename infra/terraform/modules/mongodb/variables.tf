variable "namespace" {
  description = "Namespace to deploy into"
  type        = string
}

variable "labels" {
  description = "Labels on every Kubernetes resource, to filter them by"
  type        = map(string)
  default     = {}
}

variable "image" {
  description = "Container image of MongoDB"
  type        = string
}

variable "replicas" {
  description = "Members of the replica set"
  type        = number
  default     = 3
}

variable "root_password" {
  description = "Password of the root user, set when a member first starts"
  type        = string
  sensitive   = true
}

variable "key" {
  description = "Key the members authenticate each other with: 6 to 1024 base64 characters"
  type        = string
  sensitive   = true
}

variable "storage_size" {
  description = "Size of the volume of each member"
  type        = string
  default     = "1Gi"
}

variable "storage_class_name" {
  description = "StorageClass of those volumes; null uses the cluster's default"
  type        = string
  default     = null
}
