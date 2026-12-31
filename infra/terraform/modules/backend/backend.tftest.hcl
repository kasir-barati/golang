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

run "keeps_secrets_out_of_the_pod_spec" {
  command = plan

  variables {
    secret_environment = { MONGODB_URI = "mongodb://chat:password@mongodb/chat" }
  }

  assert {
    condition     = length(kubernetes_deployment_v1.backend.spec[0].template[0].spec[0].container[0].env) == 0 && toset(keys(nonsensitive(kubernetes_secret_v1.backend.data))) == toset(["MONGODB_URI"])
    error_message = "the connection string carries a password and must be in the Secret"
  }
}

run "rejects_zero_replicas" {
  command = plan

  variables {
    replicas = 0
  }

  expect_failures = [var.replicas]
}
