mock_provider "kubernetes" {}

run "creates_a_labelled_namespace" {
  command = plan

  variables {
    name   = "chat"
    labels = { Project = "chat" }
  }

  assert {
    condition     = kubernetes_namespace_v1.this.metadata[0].name == "chat"
    error_message = "the namespace must carry the given name"
  }

  assert {
    condition     = kubernetes_namespace_v1.this.metadata[0].labels["Project"] == "chat"
    error_message = "the namespace must carry the given labels"
  }
}
