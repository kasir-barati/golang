mock_provider "kubernetes" {}

variables {
  namespace = "chat"
  image     = "chat-service:test"
}

run "runs_two_pods_of_the_image_by_default" {
  command = plan

  assert {
    condition     = kubernetes_deployment_v1.backend.spec[0].replicas == "2" && kubernetes_deployment_v1.backend.spec[0].template[0].spec[0].container[0].image == "chat-service:test"
    error_message = "two pods of the given image must run"
  }
}

run "passes_the_environment_to_the_container" {
  command = plan

  variables {
    environment = { OTEL_ENABLED = "false" }
  }

  assert {
    condition     = one([for e in kubernetes_deployment_v1.backend.spec[0].template[0].spec[0].container[0].env : e.value if e.name == "OTEL_ENABLED"]) == "false"
    error_message = "the environment must reach the container"
  }
}

run "rejects_zero_replicas" {
  command = plan

  variables {
    replicas = 0
  }

  expect_failures = [var.replicas]
}
