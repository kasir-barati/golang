module "app" {
  source = "../../modules/app"

  labels = var.labels
  image  = var.image
}
