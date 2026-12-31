variable "namespace" {
  description = "Namespace everything is deployed into"
  type        = string
  default     = "chat"
}

variable "labels" {
  description = "Labels on every Kubernetes resource, to filter them by"
  type        = map(string)
  default     = {}
}

variable "image" {
  description = "Container image of the service"
  type        = string
}

variable "replicas" {
  description = "Fewest pods that run the service"
  type        = number
  default     = 2
}

variable "environment" {
  description = "Environment variables of the service"
  type        = map(string)
  default     = {}
}

variable "ingress_class_name" {
  description = "Ingress class of the app's IngressRoute"
  type        = string
  default     = "traefik"
}

variable "mongodb_image" {
  description = "Container image of MongoDB"
  type        = string
  default     = "mongo:8.0"
}

variable "mongodb_root_password" {
  description = "Password of the MongoDB root user"
  type        = string
  sensitive   = true
}

variable "mongodb_password" {
  description = "Password of the MongoDB user of the service"
  type        = string
  sensitive   = true
}

variable "mongodb_key" {
  description = "Key the replica set members authenticate each other with: 6 to 1024 base64 characters"
  type        = string
  sensitive   = true
}

variable "max_replicas" {
  description = "Most pods the autoscaler may start"
  type        = number
  default     = 10
}

variable "prometheus_url" {
  description = "Prometheus that scrapes Traefik"
  type        = string
  default     = "http://prometheus.observability.svc:9090"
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
