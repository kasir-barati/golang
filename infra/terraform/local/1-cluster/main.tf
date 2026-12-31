resource "kind_cluster" "this" {
  name            = var.cluster_name
  wait_for_ready  = true
  kubeconfig_path = "${path.module}/${var.cluster_name}-config"

  kind_config {
    kind        = "Cluster"
    api_version = "kind.x-k8s.io/v1alpha4"

    node {
      role = "control-plane"

      kubeadm_config_patches = [
        <<-EOT
          kind: InitConfiguration
          nodeRegistration:
            kubeletExtraArgs:
              node-labels: "ingress-ready=true"
        EOT
      ]

      extra_port_mappings {
        container_port = 80
        host_port      = var.host_port
        listen_address = "127.0.0.1"
      }
    }

    node {
      role = "worker"
    }

    node {
      role = "worker"
    }

    node {
      role = "worker"
    }
  }
}

# Images are exported for the host platform only: with Docker's containerd image store a pulled image is a multi-platform index that `kind load docker-image` cannot import.
resource "terraform_data" "load_images" {
  triggers_replace = [kind_cluster.this.id, var.image, var.traefik_image, var.mongodb_image, var.prometheus_image]

  provisioner "local-exec" {
    command = <<-EOT
      platform="$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')"
      archive_dir="$(mktemp -d)"
      trap 'rm -rf "$${archive_dir:?}"' EXIT
      for image in ${var.image} ${var.traefik_image} ${var.mongodb_image} ${var.prometheus_image}; do
        docker image inspect "$image" > /dev/null 2>&1 || docker pull "$image" || exit 1
        docker save --platform "$platform" "$image" -o "$archive_dir/image.tar" || exit 1
        kind load image-archive "$archive_dir/image.tar" --name ${var.cluster_name} || exit 1
      done
    EOT
  }
}

module "traefik_namespace" {
  source = "../../modules/namespace"

  name   = "traefik"
  labels = var.labels

  depends_on = [kind_cluster.this]
}

# Traefik's IngressRoute, Middleware and ServersTransport. They must exist before 2-app is planned.
# `task traefik:crds` downloads the file and records which Traefik version it is from.
resource "terraform_data" "traefik_crds" {
  triggers_replace = [kind_cluster.this.id, filesha256("${path.module}/files/traefik-crds.yaml")]

  provisioner "local-exec" {
    # Server side: the definitions are too big for the annotation a client side apply adds.
    command = <<-EOT
      kubectl apply --server-side -f "${path.module}/files/traefik-crds.yaml" &&
        kubectl wait --for=condition=established --timeout=60s -f "${path.module}/files/traefik-crds.yaml"
    EOT

    environment = {
      KUBECONFIG = kind_cluster.this.kubeconfig_path
    }
  }
}

module "ingress" {
  source = "../../modules/ingress"

  namespace = module.traefik_namespace.name
  labels    = var.labels
  image     = var.traefik_image

  depends_on = [terraform_data.load_images, terraform_data.traefik_crds]
}

module "observability_namespace" {
  source = "../../modules/namespace"

  name   = "observability"
  labels = var.labels

  depends_on = [kind_cluster.this]
}

module "observability" {
  source = "../../modules/observability"

  namespace              = module.observability_namespace.name
  labels                 = var.labels
  image                  = var.prometheus_image
  traefik_metrics_target = module.ingress.metrics_target

  depends_on = [terraform_data.load_images]
}

module "keda_namespace" {
  source = "../../modules/namespace"

  name   = "keda"
  labels = var.labels

  depends_on = [kind_cluster.this]
}

module "keda" {
  source = "../../modules/keda"

  namespace = module.keda_namespace.name
}
