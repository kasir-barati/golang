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
  description = "Container image of the service"
  type        = string
}

variable "replicas" {
  description = "How many pods run the service"
  type        = number
  default     = 2

  validation {
    condition     = var.replicas >= 1
    error_message = "replicas must be at least 1"
  }
}

variable "environment" {
  description = "Environment variables of the service"
  type        = map(string)
  default     = {}
}

variable "secret_environment" {
  description = "Environment variables that hold secrets; stored in a Secret instead of the pod spec"
  type        = map(string)
  default     = {}
  sensitive   = true
}
