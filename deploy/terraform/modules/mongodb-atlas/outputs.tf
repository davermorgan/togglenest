output "project_id" {
  value = mongodbatlas_project.this.id
}

output "cluster_name" {
  value = mongodbatlas_advanced_cluster.this.name
}

output "srv_address" {
  description = "The cluster's mongodb+srv:// address, without credentials or options."
  value       = mongodbatlas_advanced_cluster.this.connection_strings.standard_srv
}
