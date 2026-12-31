module "namespace" {
  source = "../namespace"

  name   = var.namespace
  labels = var.labels
}

locals {
  database      = "chat"
  database_user = "chat"
}

module "mongodb" {
  source = "../mongodb"

  namespace     = module.namespace.name
  labels        = var.labels
  image         = var.mongodb_image
  root_password = var.mongodb_root_password
  key           = var.mongodb_key
}

# Starts the replica set and creates the user of the service.
module "mongodb_init" {
  source = "../job"

  namespace = module.namespace.name
  labels    = var.labels
  name      = "mongodb-init"
  image     = var.mongodb_image
  command   = ["mongosh", "--nodb", "--quiet", "--eval", file("${path.module}/files/init-mongodb.js")]

  environment = {
    MONGODB_HOSTS       = join(",", module.mongodb.hosts)
    MONGODB_REPLICA_SET = module.mongodb.replica_set
    MONGODB_DATABASE    = local.database
    MONGODB_USER        = local.database_user
  }

  secret_environment = {
    MONGODB_ROOT_PASSWORD = var.mongodb_root_password
    MONGODB_PASSWORD      = var.mongodb_password
  }
}

module "backend" {
  source = "../backend"

  namespace   = module.namespace.name
  labels      = var.labels
  image       = var.image
  replicas    = var.replicas
  environment = var.environment

  secret_environment = {
    MONGODB_URI = "mongodb://${local.database_user}:${urlencode(var.mongodb_password)}@${join(",", module.mongodb.hosts)}/${local.database}?replicaSet=${module.mongodb.replica_set}&authSource=${local.database}"
  }

  depends_on = [module.mongodb_init]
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
