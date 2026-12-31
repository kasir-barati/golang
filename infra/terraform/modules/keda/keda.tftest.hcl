mock_provider "helm" {}

variables {
  namespace = "keda"
}

run "installs_the_pinned_chart" {
  command = plan

  assert {
    condition     = helm_release.keda.chart == "keda" && helm_release.keda.version == "2.21.2" && helm_release.keda.namespace == "keda"
    error_message = "the pinned KEDA chart must be installed into its namespace"
  }
}
