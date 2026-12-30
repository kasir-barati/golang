output "ingress_class_name" {
  description = "Name of the IngressClass Traefik serves"
  value       = kubernetes_ingress_class_v1.traefik.metadata[0].name
}
