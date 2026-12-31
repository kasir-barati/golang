output "hosts" {
  description = "Address of every member, as the replica set knows them"
  value = [
    for i in range(var.replicas) :
    "${kubernetes_stateful_set_v1.mongodb.metadata[0].name}-${i}.${kubernetes_service_v1.mongodb.metadata[0].name}:${local.port}"
  ]
}

output "replica_set" {
  description = "Name of the replica set"
  value       = local.replica_set
}
