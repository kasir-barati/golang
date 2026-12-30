module "namespace" {
  source = "../namespace"

  name   = var.namespace
  labels = var.labels
}

module "backend" {
  source = "../backend"

  namespace   = module.namespace.name
  labels      = var.labels
  image       = var.image
  replicas    = var.replicas
  environment = var.environment
}

resource "kubernetes_ingress_v1" "app" {
  metadata {
    name      = "app"
    namespace = module.namespace.name
    labels    = var.labels
  }

  spec {
    ingress_class_name = var.ingress_class_name

    rule {
      http {
        path {
          path      = "/"
          path_type = "Prefix"

          backend {
            service {
              name = module.backend.service_name

              port {
                number = module.backend.service_port
              }
            }
          }
        }
      }
    }
  }
}
