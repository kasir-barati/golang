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
  description = "How many pods run the service"
  type        = number
  default     = 2
}

variable "environment" {
  description = "Environment variables of the service"
  type        = map(string)
  default     = {}
}

variable "ingress_class_name" {
  description = "IngressClass of the app's Ingress"
  type        = string
  default     = "traefik"
}
