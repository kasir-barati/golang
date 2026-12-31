output "service_name" {
  description = "Name of the Service in front of the pods"
  value       = kubernetes_service_v1.backend.metadata[0].name
}

output "service_port" {
  description = "Port of that Service"
  value       = kubernetes_service_v1.backend.spec[0].port[0].port
}

output "deployment_name" {
  description = "Name of the Deployment that runs the pods"
  value       = kubernetes_deployment_v1.backend.metadata[0].name
}
