variable "cluster_name" {
  description = "Name of the kind cluster 1-cluster created"
  type        = string
  default     = "chat"
}

variable "image" {
  description = "Image of the service, already loaded into the cluster"
  type        = string
}

variable "labels" {
  description = "Labels on every Kubernetes resource, to filter them by"
  type        = map(string)
  default     = { Project = "chat" }
}
