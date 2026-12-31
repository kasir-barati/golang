variable "cluster_name" {
  description = "Name of the kind cluster"
  type        = string
  default     = "chat"
}

variable "host_port" {
  description = "Port on the host that reaches Traefik"
  type        = number
  default     = 8080
}

variable "image" {
  description = "Image of the service, already built on the host"
  type        = string
}

variable "traefik_image" {
  description = "Image of Traefik, pulled on the host if missing"
  type        = string
  default     = "traefik:v3.6.8"
}

variable "mongodb_image" {
  description = "Image of MongoDB, pulled on the host if missing"
  type        = string
}

variable "labels" {
  description = "Labels on every Kubernetes resource, to filter them by"
  type        = map(string)
  default     = { Project = "chat" }
}

variable "prometheus_image" {
  description = "Image of Prometheus, pulled on the host if missing"
  type        = string
  default     = "prom/prometheus:v3.17.0"
}
