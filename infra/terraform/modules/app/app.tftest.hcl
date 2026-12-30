mock_provider "kubernetes" {}

variables {
  image = "chat-service:test"
}

run "routes_the_ingress_to_the_backend" {
  command = apply

  assert {
    condition     = kubernetes_ingress_v1.app.spec[0].ingress_class_name == "traefik" && kubernetes_ingress_v1.app.spec[0].rule[0].http[0].path[0].backend[0].service[0].name == "backend"
    error_message = "the Ingress must send requests to the backend Service"
  }

  assert {
    condition     = output.namespace == "chat"
    error_message = "everything must be deployed into the chat namespace"
  }
}
