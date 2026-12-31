module "app" {
  source = "../../modules/app"

  labels = var.labels
  image  = var.image

  mongodb_image         = var.mongodb_image
  mongodb_root_password = var.mongodb_root_password
  mongodb_password      = var.mongodb_password
  mongodb_key           = var.mongodb_key

  in_flight_per_pod = var.in_flight_per_pod
  environment = { for name, value in {
    LLM_MAX_LATENCY                 = var.LLM_MAX_LATENCY
    LLM_FAILURE_RATE                = var.LLM_FAILURE_RATE
    LLM_TIMEOUT                     = var.LLM_TIMEOUT
    DB_TIMEOUT                      = var.DB_TIMEOUT
    MAX_IN_FLIGHT                   = var.MAX_IN_FLIGHT
    OTEL_ENABLED                    = var.OTEL_ENABLED
    OTEL_LOG_SHIPPING               = var.OTEL_LOG_SHIPPING
    OTEL_EXPORTER_OTLP_ENDPOINT     = var.OTEL_EXPORTER_OTLP_ENDPOINT
    OTEL_TRACES_SAMPLER             = var.OTEL_TRACES_SAMPLER
    OTEL_TRACES_SAMPLER_ARG         = var.OTEL_TRACES_SAMPLER_ARG
    OTEL_SERVICE_NAME               = var.OTEL_SERVICE_NAME
    OTEL_BSP_MAX_QUEUE_SIZE         = var.OTEL_BSP_MAX_QUEUE_SIZE
    OTEL_BSP_MAX_EXPORT_BATCH_SIZE  = var.OTEL_BSP_MAX_EXPORT_BATCH_SIZE
    OTEL_BSP_SCHEDULE_DELAY         = var.OTEL_BSP_SCHEDULE_DELAY
    OTEL_BSP_EXPORT_TIMEOUT         = var.OTEL_BSP_EXPORT_TIMEOUT
    OTEL_BLRP_MAX_QUEUE_SIZE        = var.OTEL_BLRP_MAX_QUEUE_SIZE
    OTEL_BLRP_MAX_EXPORT_BATCH_SIZE = var.OTEL_BLRP_MAX_EXPORT_BATCH_SIZE
    OTEL_BLRP_SCHEDULE_DELAY        = var.OTEL_BLRP_SCHEDULE_DELAY
    OTEL_BLRP_EXPORT_TIMEOUT        = var.OTEL_BLRP_EXPORT_TIMEOUT
  } : name => value if value != null }
}
