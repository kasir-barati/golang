output "ingress_class_name" {
  description = "Ingress class of the IngressRoutes Traefik serves"
  value       = var.ingress_class_name
}

output "metrics_target" {
  description = "host:port where Traefik serves its metrics"
  value       = "${kubernetes_service_v1.metrics.metadata[0].name}.${var.namespace}.svc:8082"
}
