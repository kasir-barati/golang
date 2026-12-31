# Local stand-in for the cloud platform's Traefik; a cloud root does not call this module.
resource "kubernetes_service_account_v1" "traefik" {
  metadata {
    name      = "traefik"
    namespace = var.namespace
    labels    = var.labels
  }
}

# The app's IngressRoute lives in a namespace that does not exist yet when Traefik is installed, so Traefik watches all of them.
resource "kubernetes_cluster_role_v1" "traefik" {
  metadata {
    name   = "traefik"
    labels = var.labels
  }

  rule {
    api_groups = [""]
    resources  = ["services", "secrets", "nodes", "configmaps"]
    verbs      = ["list", "watch"]
  }

  rule {
    api_groups = ["discovery.k8s.io"]
    resources  = ["endpointslices"]
    verbs      = ["list", "watch"]
  }

  rule {
    api_groups = ["traefik.io"]
    resources = [
      "ingressroutes", "ingressroutetcps", "ingressrouteudps", "middlewares", "middlewaretcps",
      "serverstransports", "serverstransporttcps", "tlsoptions", "tlsstores", "traefikservices",
    ]
    verbs = ["get", "list", "watch"]
  }
}

resource "kubernetes_cluster_role_binding_v1" "traefik" {
  metadata {
    name   = "traefik"
    labels = var.labels
  }

  role_ref {
    api_group = "rbac.authorization.k8s.io"
    kind      = "ClusterRole"
    name      = kubernetes_cluster_role_v1.traefik.metadata[0].name
  }

  subject {
    kind      = "ServiceAccount"
    name      = kubernetes_service_account_v1.traefik.metadata[0].name
    namespace = var.namespace
  }
}

resource "kubernetes_deployment_v1" "traefik" {
  metadata {
    name      = "traefik"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    replicas = 1

    # The new pod cannot bind the host port while the old one holds it.
    strategy {
      type = "Recreate"
    }

    selector {
      match_labels = { app = "traefik" }
    }

    template {
      metadata {
        labels = merge(var.labels, { app = "traefik" })
      }

      spec {
        service_account_name = kubernetes_service_account_v1.traefik.metadata[0].name

        # The kind node that maps the host port carries this label.
        node_selector = { "ingress-ready" = "true" }

        toleration {
          key      = "node-role.kubernetes.io/control-plane"
          operator = "Exists"
          effect   = "NoSchedule"
        }

        container {
          name  = "traefik"
          image = var.image

          args = [
            "--providers.kubernetescrd=true",
            "--providers.kubernetescrd.ingressclass=${var.ingress_class_name}",
            "--entrypoints.web.address=:80",
            "--ping=true",
            # Autoscaling reads the metrics of the services.
            "--entrypoints.metrics.address=:8082",
            "--metrics.prometheus=true",
            "--metrics.prometheus.entrypoint=metrics",
            "--accesslog=true",
          ]

          port {
            name           = "web"
            container_port = 80
            host_port      = 80
          }

          readiness_probe {
            http_get {
              path = "/ping"
              port = 8080
            }
            period_seconds = 5
          }
        }
      }
    }
  }

  depends_on = [kubernetes_cluster_role_binding_v1.traefik]
}

resource "kubernetes_service_v1" "metrics" {
  metadata {
    name      = "traefik-metrics"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    selector = { app = "traefik" }

    port {
      port        = 8082
      target_port = 8082
    }
  }
}
