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

run "survives_rollouts_and_disruptions" {
  command = plan

  assert {
    condition     = kubernetes_deployment_v1.backend.spec[0].strategy[0].rolling_update[0].max_unavailable == "0" && kubernetes_pod_disruption_budget_v1.backend.spec[0].max_unavailable == "1"
    error_message = "a rollout must keep every pod, and a drain may take only one"
  }

  assert {
    condition     = kubernetes_deployment_v1.backend.spec[0].template[0].spec[0].container[0].readiness_probe[0].http_get[0].path == "/readyz" && kubernetes_deployment_v1.backend.spec[0].template[0].spec[0].container[0].liveness_probe[0].http_get[0].path == "/livez"
    error_message = "readiness must follow MongoDB, liveness must not"
  }

  assert {
    condition     = kubernetes_deployment_v1.backend.spec[0].template[0].spec[0].topology_spread_constraint[0].topology_key == "kubernetes.io/hostname"
    error_message = "the pods must be spread over nodes"
  }
}

run "waits_before_stopping_a_pod" {
  command = plan

  assert {
    condition     = kubernetes_deployment_v1.backend.spec[0].template[0].spec[0].container[0].lifecycle[0].pre_stop[0].exec[0].command == tolist(["/bin/sleep", "5"]) && kubernetes_deployment_v1.backend.spec[0].template[0].spec[0].termination_grace_period_seconds == 30
    error_message = "a pod must keep serving for a moment, within its grace period"
  }
}

run "rejects_zero_replicas" {
  command = plan

  variables {
    replicas = 0
  }

  expect_failures = [var.replicas]
}
