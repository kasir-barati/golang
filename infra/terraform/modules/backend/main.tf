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

# Gets a new random ID whenever the Secret changes.
resource "terraform_data" "secret_revision" {
  triggers_replace = var.secret_environment
}

resource "kubernetes_deployment_v1" "backend" {
  metadata {
    name      = "backend"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    replicas = var.replicas

    # A new pod has to be ready for a moment before an old one is stopped.
    min_ready_seconds = 5

    strategy {
      type = "RollingUpdate"

      rolling_update {
        max_surge       = "1"
        max_unavailable = "0"
      }
    }

    selector {
      match_labels = { app = "backend" }
    }

    template {
      metadata {
        labels = merge(var.labels, { app = "backend" })

        # Pods only read a Secret when they start, so a changed one has to roll them.
        # A hash of the content would let anyone who sees the pod guess the password.
        annotations = {
          "secret-revision" = terraform_data.secret_revision.id
        }
      }

      spec {
        enable_service_links             = false
        termination_grace_period_seconds = var.termination_grace_period_seconds

        # Spread the pods over nodes, so that losing one leaves others running.
        topology_spread_constraint {
          max_skew           = 1
          topology_key       = "kubernetes.io/hostname"
          when_unsatisfiable = "ScheduleAnyway"

          label_selector {
            match_labels = { app = "backend" }
          }
        }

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

          # Kubernetes sends SIGTERM only after this, while the load balancer is
          # still learning that the pod is going away.
          lifecycle {
            pre_stop {
              exec {
                command = ["/bin/sleep", tostring(var.pre_stop_seconds)]
              }
            }
          }

          resources {
            requests = var.resources.requests
            limits   = var.resources.limits
          }

          # Does not look at MongoDB: restarting the pod would not bring it back.
          liveness_probe {
            http_get {
              path = "/livez"
              port = "http"
            }
            period_seconds    = 10
            failure_threshold = 3
          }

          readiness_probe {
            http_get {
              path = "/readyz"
              port = "http"
            }
            period_seconds = 5
            # Longer than the database deadline of the service.
            timeout_seconds   = 5
            failure_threshold = 2
          }
        }
      }
    }
  }

  # The autoscaler sets the number of pods afterwards; an apply must not undo it.
  lifecycle {
    ignore_changes = [spec[0].replicas]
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

resource "kubernetes_pod_disruption_budget_v1" "backend" {
  metadata {
    name      = "backend"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    max_unavailable = "1"

    selector {
      match_labels = { app = "backend" }
    }
  }
}
