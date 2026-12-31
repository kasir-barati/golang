mock_provider "kubernetes" {}

variables {
  namespace     = "chat"
  image         = "mongo:8.0"
  root_password = "root-password"
  key           = "testkey123"
}

run "runs_a_three_member_replica_set_with_a_key_file" {
  command = apply

  assert {
    condition     = kubernetes_stateful_set_v1.mongodb.spec[0].replicas == "3" && contains(kubernetes_stateful_set_v1.mongodb.spec[0].template[0].spec[0].container[0].args, "--keyFile")
    error_message = "three members must run with authentication"
  }

  assert {
    condition     = join(",", output.hosts) == "mongodb-0.mongodb:27017,mongodb-1.mongodb:27017,mongodb-2.mongodb:27017"
    error_message = "every member must have its own address"
  }
}

run "keeps_a_majority_when_a_node_is_drained" {
  command = plan

  assert {
    condition     = kubernetes_stateful_set_v1.mongodb.spec[0].template[0].spec[0].affinity[0].pod_anti_affinity[0].required_during_scheduling_ignored_during_execution[0].topology_key == "kubernetes.io/hostname" && kubernetes_pod_disruption_budget_v1.mongodb.spec[0].max_unavailable == "1"
    error_message = "one member per node, and only one may be evicted"
  }
}

run "keeps_the_password_out_of_the_pod_spec" {
  command = plan

  assert {
    condition     = alltrue([for e in kubernetes_stateful_set_v1.mongodb.spec[0].template[0].spec[0].container[0].env : e.value != "root-password"])
    error_message = "the root password must come from the Secret"
  }
}
