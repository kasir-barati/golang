resource "kubernetes_secret_v1" "job" {
  metadata {
    name      = var.name
    namespace = var.namespace
    labels    = var.labels
  }

  data = var.secret_environment
}

resource "kubernetes_job_v1" "job" {
  metadata {
    name      = var.name
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    backoff_limit = var.backoff_limit

    template {
      metadata {
        labels = merge(var.labels, { app = var.name })
      }

      spec {
        restart_policy       = "OnFailure"
        enable_service_links = false

        container {
          name    = "job"
          image   = var.image
          command = var.command

          env_from {
            secret_ref {
              name = kubernetes_secret_v1.job.metadata[0].name
            }
          }

          dynamic "env" {
            for_each = var.environment
            content {
              name  = env.key
              value = env.value
            }
          }
        }
      }
    }
  }

  wait_for_completion = true

  timeouts {
    create = var.timeout
  }
}
