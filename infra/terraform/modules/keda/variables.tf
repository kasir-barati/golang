variable "namespace" {
  description = "Namespace to deploy into"
  type        = string
}

variable "chart_version" {
  description = "Version of the KEDA chart"
  type        = string
  default     = "2.21.2"
}
