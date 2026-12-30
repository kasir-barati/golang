provider "kubernetes" {
  config_path = "${path.module}/../1-cluster/${var.cluster_name}-config"
}
