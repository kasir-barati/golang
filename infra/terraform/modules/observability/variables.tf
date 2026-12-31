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
  description = "Container image of Prometheus"
  type        = string
}

variable "traefik_metrics_target" {
  description = "host:port where Traefik serves its metrics"
  type        = string
}
