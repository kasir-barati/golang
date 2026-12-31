mock_provider "kubernetes" {}

variables {
  namespace              = "observability"
  image                  = "prom/prometheus:v3.17.0"
  traefik_metrics_target = "traefik-metrics.traefik.svc:8082"
}

run "scrapes_traefik" {
  command = apply

  assert {
    condition     = strcontains(kubernetes_config_map_v1.prometheus.data["prometheus.yml"], "traefik-metrics.traefik.svc:8082")
    error_message = "Prometheus must scrape Traefik"
  }

  assert {
    condition     = output.url == "http://prometheus.observability.svc:9090"
    error_message = "the output must be where the Service answers"
  }
}
