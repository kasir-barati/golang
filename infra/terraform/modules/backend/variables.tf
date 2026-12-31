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

variable "pre_stop_seconds" {
  description = "How long a pod keeps serving before it is told to stop, until the load balancer stops sending to it"
  type        = number
  default     = 5
}

variable "termination_grace_period_seconds" {
  description = "When a stopping pod is killed: longer than pre_stop_seconds plus the longest request"
  type        = number
  default     = 30
}

variable "resources" {
  description = "CPU and memory of each pod"
  type = object({
    requests = map(string)
    limits   = map(string)
  })
  default = {
    requests = { cpu = "50m", memory = "64Mi" }
    limits   = { cpu = "500m", memory = "128Mi" }
  }
}
