variable "cluster_name" {
  description = "Name of the kind cluster 1-cluster created"
  type        = string
  default     = "chat"
}

variable "image" {
  description = "Image of the service, already loaded into the cluster"
  type        = string
}

variable "mongodb_image" {
  description = "Image of MongoDB, already loaded into the cluster"
  type        = string
}

variable "labels" {
  description = "Labels on every Kubernetes resource, to filter them by"
  type        = map(string)
  default     = { Project = "chat" }
}

# The defaults below are for the throwaway local cluster only.
variable "mongodb_root_password" {
  description = "Password of the MongoDB root user"
  type        = string
  default     = "local-root-password"
  sensitive   = true
}

variable "mongodb_password" {
  description = "Password of the MongoDB user of the service"
  type        = string
  default     = "local-password"
  sensitive   = true
}

variable "mongodb_key" {
  description = "Key the replica set members authenticate each other with"
  type        = string
  default     = "localonlykey"
  sensitive   = true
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

# Settings of the service, one TF_VAR_<name> each in .env. Unset keeps the default of the service.
variable "LLM_MAX_LATENCY" {
  description = "Longest a call to the fake model takes, such as 5s"
  type        = string
  default     = null
}

variable "LLM_FAILURE_RATE" {
  description = "Share of calls to the model that fail, from 0 to 1"
  type        = string
  default     = null
}

variable "LLM_TIMEOUT" {
  description = "Longest the service waits for the model"
  type        = string
  default     = null
}

variable "DB_TIMEOUT" {
  description = "Longest a database call may take"
  type        = string
  default     = null
}

variable "MAX_IN_FLIGHT" {
  description = "/api requests one pod serves at once"
  type        = string
  default     = null
}

variable "OTEL_ENABLED" {
  description = "Whether to export traces: true or false"
  type        = string
  default     = null
}

variable "OTEL_LOG_SHIPPING" {
  description = "Set to otlp to also ship logs to the collector"
  type        = string
  default     = null
}

variable "OTEL_EXPORTER_OTLP_ENDPOINT" {
  description = "URL of the OpenTelemetry collector"
  type        = string
  default     = null
}

variable "OTEL_TRACES_SAMPLER" {
  description = "Sampler of the traces, such as parentbased_traceidratio"
  type        = string
  default     = null
}

variable "OTEL_TRACES_SAMPLER_ARG" {
  description = "Argument of the sampler, such as the share of traces to keep"
  type        = string
  default     = null
}

variable "OTEL_SERVICE_NAME" {
  description = "Service name on the exported telemetry"
  type        = string
  default     = null
}

variable "OTEL_BSP_MAX_QUEUE_SIZE" {
  description = "Most spans waiting to be exported"
  type        = string
  default     = null
}

variable "OTEL_BSP_MAX_EXPORT_BATCH_SIZE" {
  description = "Most spans in one export"
  type        = string
  default     = null
}

variable "OTEL_BSP_SCHEDULE_DELAY" {
  description = "Milliseconds between span exports"
  type        = string
  default     = null
}

variable "OTEL_BSP_EXPORT_TIMEOUT" {
  description = "Milliseconds a span export may take"
  type        = string
  default     = null
}

variable "OTEL_BLRP_MAX_QUEUE_SIZE" {
  description = "Most log records waiting to be exported"
  type        = string
  default     = null
}

variable "OTEL_BLRP_MAX_EXPORT_BATCH_SIZE" {
  description = "Most log records in one export"
  type        = string
  default     = null
}

variable "OTEL_BLRP_SCHEDULE_DELAY" {
  description = "Milliseconds between log exports"
  type        = string
  default     = null
}

variable "OTEL_BLRP_EXPORT_TIMEOUT" {
  description = "Milliseconds a log export may take"
  type        = string
  default     = null
}
