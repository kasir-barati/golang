mock_provider "kubernetes" {}

variables {
  namespace = "traefik"
  image     = "traefik:v3.6.8"
}

run "serves_the_ingress_class_on_the_host_port" {
  command = plan

  variables {
    ingress_class_name = "chat"
  }

  assert {
    condition     = kubernetes_ingress_class_v1.traefik.metadata[0].name == "chat" && contains(kubernetes_deployment_v1.traefik.spec[0].template[0].spec[0].container[0].args, "--providers.kubernetesingress.ingressclass=chat")
    error_message = "Traefik must watch the Ingress objects of its class"
  }

  assert {
    condition     = kubernetes_deployment_v1.traefik.spec[0].template[0].spec[0].container[0].port[0].host_port == 80
    error_message = "Traefik must be reachable on port 80 of its node"
  }
}
