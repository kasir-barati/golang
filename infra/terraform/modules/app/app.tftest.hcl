mock_provider "kubernetes" {}

variables {
  image                 = "chat-service:test"
  mongodb_root_password = "root-password"
  mongodb_password      = "password"
  mongodb_key           = "testkey123"
}

run "routes_to_the_backend_through_the_policies" {
  command = apply

  assert {
    condition     = alltrue([for route in kubernetes_manifest.method_routes.manifest.spec.routes : route.services[0].name == "backend" && route.services[0].serversTransport == "app"])
    error_message = "every route must send requests to the backend Service, within the timeout"
  }

  assert {
    condition     = [for route in kubernetes_manifest.method_routes.manifest.spec.routes : contains([for m in route.middlewares : m.name], "retry")] == [true, false] && strcontains(kubernetes_manifest.method_routes.manifest.spec.routes[0].match, "Method(`GET`)")
    error_message = "only GET may be retried"
  }

  assert {
    condition     = [for m in kubernetes_manifest.ingress_route.manifest.spec.routes[0].middlewares : m.name] == ["rate-limit", "in-flight-header", "in-flight"] && kubernetes_manifest.method_routes.manifest.spec.parentRefs[0].name == "app"
    error_message = "the limits must count all requests together, on the parent route"
  }

  assert {
    condition     = alltrue([for route in kubernetes_manifest.method_routes.manifest.spec.routes : contains([for m in route.middlewares : m.name], "circuit-breaker")])
    error_message = "every route must have a circuit breaker"
  }

  assert {
    condition     = kubernetes_manifest.scaled_object.manifest.spec.minReplicaCount == 2 && kubernetes_manifest.scaled_object.manifest.spec.maxReplicaCount == 10 && kubernetes_manifest.scaled_object.manifest.spec.scaleTargetRef.name == "backend"
    error_message = "the service must be scaled between 2 and 10 pods"
  }

  assert {
    condition     = strcontains(kubernetes_manifest.scaled_object.manifest.spec.triggers[0].metadata.query, "traefik_service_request_duration_seconds_sum{service=~\"chat-app-by-method-.*\"}")
    error_message = "the service must be scaled on the time Traefik spends on its requests"
  }

  assert {
    condition     = output.namespace == "chat"
    error_message = "everything must be deployed into the chat namespace"
  }
}

run "scales_on_the_given_requests_per_pod" {
  command = apply

  variables {
    in_flight_per_pod = 30
  }

  assert {
    condition     = kubernetes_manifest.scaled_object.manifest.spec.triggers[0].metadata.threshold == "30"
    error_message = "the autoscaler must aim for the given number of requests per pod"
  }
}
