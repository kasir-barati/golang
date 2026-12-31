module "app" {
  source = "../../modules/app"

  labels = var.labels
  image  = var.image

  mongodb_image         = var.mongodb_image
  mongodb_root_password = var.mongodb_root_password
  mongodb_password      = var.mongodb_password
  mongodb_key           = var.mongodb_key

  in_flight_per_pod = var.in_flight_per_pod
  environment       = var.environment
}
