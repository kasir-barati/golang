locals {
  replica_set = "rs0"
  port        = 27017
}

resource "kubernetes_secret_v1" "mongodb" {
  metadata {
    name      = "mongodb"
    namespace = var.namespace
    labels    = var.labels
  }

  data = {
    root-password = var.root_password
    key           = var.key
  }
}

# Headless, so every member has a stable DNS name. The members have to resolve each other before they are ready.
resource "kubernetes_service_v1" "mongodb" {
  metadata {
    name      = "mongodb"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    cluster_ip                  = "None"
    publish_not_ready_addresses = true
    selector                    = { app = "mongodb" }

    port {
      port = local.port
    }
  }
}

resource "kubernetes_stateful_set_v1" "mongodb" {
  metadata {
    name      = "mongodb"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    replicas              = var.replicas
    service_name          = kubernetes_service_v1.mongodb.metadata[0].name
    pod_management_policy = "Parallel"

    selector {
      match_labels = { app = "mongodb" }
    }

    template {
      metadata {
        labels = merge(var.labels, { app = "mongodb" })
      }

      spec {
        enable_service_links = false

        # One member per node, so that draining a node leaves a majority.
        affinity {
          pod_anti_affinity {
            required_during_scheduling_ignored_during_execution {
              topology_key = "kubernetes.io/hostname"

              label_selector {
                match_labels = { app = "mongodb" }
              }
            }
          }
        }

        # mongod refuses a key file that others can read, which a mounted Secret always is for its user.
        init_container {
          name    = "key"
          image   = var.image
          command = ["sh", "-c", "install -o mongodb -g mongodb -m 400 /secret/key /key/key"]

          volume_mount {
            name       = "secret"
            mount_path = "/secret"
            read_only  = true
          }

          volume_mount {
            name       = "key"
            mount_path = "/key"
          }
        }

        container {
          name  = "mongodb"
          image = var.image
          args  = ["--replSet", local.replica_set, "--keyFile", "/key/key", "--bind_ip_all"]

          port {
            name           = "mongodb"
            container_port = local.port
          }

          resources {
            requests = { cpu = "100m", memory = "256Mi" }
            limits   = { cpu = "1", memory = "1Gi" }
          }

          env {
            name  = "MONGO_INITDB_ROOT_USERNAME"
            value = "root"
          }

          env {
            name = "MONGO_INITDB_ROOT_PASSWORD"
            value_from {
              secret_key_ref {
                name = kubernetes_secret_v1.mongodb.metadata[0].name
                key  = "root-password"
              }
            }
          }

          readiness_probe {
            exec {
              command = ["mongosh", "--quiet", "--eval", "db.adminCommand('ping')"]
            }
            initial_delay_seconds = 5
            period_seconds        = 10
            timeout_seconds       = 10
          }

          volume_mount {
            name       = "data"
            mount_path = "/data/db"
          }

          volume_mount {
            name       = "key"
            mount_path = "/key"
            read_only  = true
          }
        }

        volume {
          name = "secret"

          secret {
            secret_name = kubernetes_secret_v1.mongodb.metadata[0].name
          }
        }

        volume {
          name = "key"

          empty_dir {}
        }
      }
    }

    volume_claim_template {
      metadata {
        name   = "data"
        labels = var.labels
      }

      spec {
        access_modes       = ["ReadWriteOnce"]
        storage_class_name = var.storage_class_name

        resources {
          requests = {
            storage = var.storage_size
          }
        }
      }
    }
  }
}

resource "kubernetes_pod_disruption_budget_v1" "mongodb" {
  metadata {
    name      = "mongodb"
    namespace = var.namespace
    labels    = var.labels
  }

  spec {
    max_unavailable = "1"

    selector {
      match_labels = { app = "mongodb" }
    }
  }
}
