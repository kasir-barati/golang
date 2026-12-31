output "url" {
  description = "Address of Prometheus inside the cluster"
  value       = "http://${kubernetes_service_v1.prometheus.metadata[0].name}.${var.namespace}.svc:9090"
}
