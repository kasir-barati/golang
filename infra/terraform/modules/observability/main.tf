# Local stand-in for the cloud platform's Prometheus; a cloud root does not call this module.
locals {
  config = yamlencode({
    # Autoscaling reads these samples, so they must not be old.
    global = { scrape_interval = "5s" }

    scrape_configs = [{
      job_name       = "traefik"
      static_configs = [{ targets = [var.traefik_metrics_target] }]
    }]
  })
}

resource "kubernetes_config_map_v1" "prometheus" {
  metadata {
    name      = "prometheus"
    namespace = var.namespace
    labels    = var.labels
  }

  data = { "prometheus.yml" = local.config }
}

resource "kubernetes_deployment_v1" "prometheus" {
  metadata {
    name      = "prometheus"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    replicas = 1

    selector {
      match_labels = { app = "prometheus" }
    }

    template {
      metadata {
        labels = merge(var.labels, { app = "prometheus" })
        # Prometheus reads its configuration at start, so a changed one has to roll it.
        annotations = { "config-hash" = sha256(local.config) }
      }

      spec {
        enable_service_links = false

        container {
          name  = "prometheus"
          image = var.image

          port {
            container_port = 9090
          }

          readiness_probe {
            http_get {
              path = "/-/ready"
              port = 9090
            }
            period_seconds = 5
          }

          volume_mount {
            name       = "config"
            mount_path = "/etc/prometheus"
          }
        }

        volume {
          name = "config"
          config_map {
            name = kubernetes_config_map_v1.prometheus.metadata[0].name
          }
        }
      }
    }
  }
}

resource "kubernetes_service_v1" "prometheus" {
  metadata {
    name      = "prometheus"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    selector = { app = "prometheus" }

    port {
      port        = 9090
      target_port = 9090
    }
  }
}
