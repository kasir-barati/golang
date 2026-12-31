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

locals {
  middlewares = {
    # Requests per second of one client IP.
    rate-limit = { rateLimit = { average = 200, burst = 400 } }
    # Without sourceCriterion Traefik counts per Host header, which the client chooses. The limit counts
    # by a header that Traefik itself sets instead, overwriting whatever the client sent under that name.
    in-flight-header = { headers = { customRequestHeaders = { X-Limit-In-Flight = "all" } } }
    in-flight        = { inFlightReq = { amount = 200, sourceCriterion = { requestHeaderName = "X-Limit-In-Flight" } } }
    # NetworkErrorRatio counts 502 and 504. The pods' 503, sent when they are full, does not count.
    circuit-breaker = { circuitBreaker = { expression = "NetworkErrorRatio() > 0.30 || ResponseCodeRatio(500, 501, 0, 600) > 0.30" } }
    # The first try and 3 retries, only while no pod has received the request.
    retry = { retry = { attempts = 4, initialInterval = "100ms" } }
  }

  # Traefik picks the longer rule first. Only GET is retried: a repeated POST could store a message twice.
  # Each route has its own breaker, so failing messages do not block listing chats.
  routes = [
    { match = "PathPrefix(`/`) && Method(`GET`)", middlewares = ["circuit-breaker", "retry"] },
    { match = "PathPrefix(`/`)", middlewares = ["circuit-breaker"] },
  ]
}

resource "kubernetes_manifest" "middleware" {
  for_each = local.middlewares

  manifest = {
    apiVersion = "traefik.io/v1alpha1"
    kind       = "Middleware"
    metadata = {
      name        = each.key
      namespace   = module.namespace.name
      labels      = var.labels
      annotations = { "kubernetes.io/ingress.class" = var.ingress_class_name }
    }
    spec = each.value
  }
}

# Caps every request: Traefik gives up and closes the connection, which cancels it in the service.
resource "kubernetes_manifest" "servers_transport" {
  manifest = {
    apiVersion = "traefik.io/v1alpha1"
    kind       = "ServersTransport"
    metadata = {
      name        = "app"
      namespace   = module.namespace.name
      labels      = var.labels
      annotations = { "kubernetes.io/ingress.class" = var.ingress_class_name }
    }
    spec = { forwardingTimeouts = { responseHeaderTimeout = "30s" } }
  }
}

# The limits sit on a parent route: on the routes below, GET and the rest would be counted separately.
resource "kubernetes_manifest" "ingress_route" {
  manifest = {
    apiVersion = "traefik.io/v1alpha1"
    kind       = "IngressRoute"
    metadata = {
      name        = "app"
      namespace   = module.namespace.name
      labels      = var.labels
      annotations = { "kubernetes.io/ingress.class" = var.ingress_class_name }
    }
    spec = {
      entryPoints = ["web"]
      routes = [{
        kind        = "Rule"
        match       = "PathPrefix(`/`)"
        middlewares = [{ name = "rate-limit" }, { name = "in-flight-header" }, { name = "in-flight" }]
      }]
    }
  }

  depends_on = [kubernetes_manifest.middleware]
}

resource "kubernetes_manifest" "method_routes" {
  manifest = {
    apiVersion = "traefik.io/v1alpha1"
    kind       = "IngressRoute"
    metadata = {
      name        = "app-by-method"
      namespace   = module.namespace.name
      labels      = var.labels
      annotations = { "kubernetes.io/ingress.class" = var.ingress_class_name }
    }
    spec = {
      parentRefs = [{ name = kubernetes_manifest.ingress_route.manifest.metadata.name }]
      routes = [for route in local.routes : {
        kind        = "Rule"
        match       = route.match
        middlewares = [for name in route.middlewares : { name = name }]
        services = [{
          name             = module.backend.service_name
          port             = module.backend.service_port
          strategy         = "wrr" # equal weights: round robin
          serversTransport = kubernetes_manifest.servers_transport.manifest.metadata.name
        }]
      }]
    }
  }
}

# Scales on the requests in flight: CPU stays low while a request waits for the model.
# Traefik's seconds spent on requests per second are the average number in flight.
resource "kubernetes_manifest" "scaled_object" {
  manifest = {
    apiVersion = "keda.sh/v1alpha1"
    kind       = "ScaledObject"
    metadata = {
      name      = "backend"
      namespace = module.namespace.name
      labels    = var.labels
    }
    spec = {
      scaleTargetRef  = { name = module.backend.deployment_name }
      minReplicaCount = var.replicas
      maxReplicaCount = var.max_replicas

      advanced = {
        horizontalPodAutoscalerConfig = {
          behavior = {
            # Slow, so that a short dip in traffic does not remove pods that are needed a moment later.
            scaleDown = {
              stabilizationWindowSeconds = 120
              policies                   = [{ type = "Pods", value = 2, periodSeconds = 60 }]
            }
          }
        }
      }

      triggers = [{
        type = "prometheus"
        metadata = {
          serverAddress = var.prometheus_url
          # A request counts when it finishes, so the window is well over the longest one.
          query     = "sum(rate(traefik_service_request_duration_seconds_sum{service=~\"${module.namespace.name}-app-by-method-.*\"}[1m]))"
          threshold = tostring(var.in_flight_per_pod)
        }
      }]
    }
  }
}
