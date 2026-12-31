locals {
  # The service always listens here.
  container_port = 8080
}

resource "kubernetes_secret_v1" "backend" {
  metadata {
    name      = "backend"
    namespace = var.namespace
    labels    = var.labels
  }

  data = var.secret_environment
}

resource "kubernetes_deployment_v1" "backend" {
  metadata {
    name      = "backend"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    replicas = var.replicas

    selector {
      match_labels = { app = "backend" }
    }

    template {
      metadata {
        labels = merge(var.labels, { app = "backend" })

        # Pods only read a Secret when they start, so a changed one has to roll them.
        annotations = {
          "checksum/secret" = nonsensitive(sha256(jsonencode(var.secret_environment)))
        }
      }

      spec {
        enable_service_links = false

        container {
          name  = "backend"
          image = var.image

          env_from {
            secret_ref {
              name = kubernetes_secret_v1.backend.metadata[0].name
            }
          }

          dynamic "env" {
            for_each = var.environment
            content {
              name  = env.key
              value = env.value
            }
          }

          port {
            name           = "http"
            container_port = local.container_port
          }
        }
      }
    }
  }
}

resource "kubernetes_service_v1" "backend" {
  metadata {
    name      = "backend"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    selector = { app = "backend" }

    port {
      port        = 80
      target_port = "http"
    }
  }
}
