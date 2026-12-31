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
  description = "Container image of Traefik"
  type        = string
}

variable "ingress_class_name" {
  description = "Ingress class of the IngressRoutes Traefik serves"
  type        = string
  default     = "traefik"
}
