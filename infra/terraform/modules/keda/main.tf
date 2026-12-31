# Local stand-in for the cloud platform's KEDA; a cloud root does not call this module.
resource "helm_release" "keda" {
  name       = "keda"
  repository = "https://kedacore.github.io/charts"
  chart      = "keda"
  version    = var.chart_version
  namespace  = var.namespace
}
