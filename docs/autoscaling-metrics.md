# Scaling on Requests in Flight: From the Proxy or From the Application

A service that mostly waits, for a language model or another slow dependency, uses little CPU while it is full. Scaling it on CPU does not work. **Requests in flight**, the ones started and not yet finished, is a better signal.

This page answers where that number should come from:

1. **Derive it** from metrics the reverse proxy already has.
2. **Report it** yourself, from a `/metrics` endpoint in the application.

The examples use Traefik, Prometheus, KEDA and Go.

## The loop

```
proxy or application  --metrics-->  Prometheus  <--query--  KEDA  -->  autoscaler  -->  pods
```

Prometheus collects the numbers. [KEDA](https://keda.sh) asks it a question and hands the answer to the Kubernetes autoscaler, which adds or removes pods:

```
pods wanted = requests in flight / requests one pod should handle
```

With 100 in flight and a target of 20 per pod, that is 5 pods.

## Option 1: derive it from the proxy

Traefik 3 has no "requests in flight" metric per service. It has the total **time spent on requests**: `traefik_service_request_duration_seconds_sum`. How fast that total grows is the average number in flight:

```
10 requests arrive each second, each takes 2 s
  -> each second adds 20 s of request time
  -> on average, 20 requests are in progress at any moment
```

This is [Little's law](https://en.wikipedia.org/wiki/Little%27s_law): in flight = arrivals per second x time each takes.

```promql
sum(rate(traefik_service_request_duration_seconds_sum{service=~"shop-api-.*"}[1m]))
```

### The catch: a request counts when it finishes

Traefik adds a request's time at its end, all at once. Keeping exactly 20 requests in flight and reading every 5 seconds gives:

| Each request takes | Readings            | Average |
| ------------------ | ------------------- | ------- |
| 2 s                | between 16 and 24   | 18.5    |
| 10 s               | 0, 40, 0, 40, 0, 40 | 20      |

The average is right. A single short reading is not. In the 10 s case the requests had started together, the worst case: nothing shows while they run, then everything lands at once.

So **average over a window several times longer than your longest usual request**, such as `[1m]` for requests of up to 5 or 10 seconds. The price is delay: with a one minute window, the number trails real traffic by about half a minute.

### Set it up

Traefik must serve its metrics:

```yaml
args:
  - --entrypoints.metrics.address=:8082
  - --metrics.prometheus=true
  - --metrics.prometheus.entrypoint=metrics
```

Prometheus collects them, through a Kubernetes Service in front of that port:

```yaml
global:
  scrape_interval: 5s
scrape_configs:
  - job_name: traefik
    static_configs:
      - targets: ["traefik-metrics.traefik.svc:8082"]
```

With several Traefik replicas, scrape each one, as in Option 2, and keep the `sum`.

## Option 2: report it from the application

The application keeps a gauge: up by one when a request starts, down by one when it ends. It is exact and immediate. In Go, with the [official Prometheus client](https://github.com/prometheus/client_golang):

```go
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func main() {
	inFlight := promauto.NewGauge(prometheus.GaugeOpts{
		Name: "http_requests_in_flight",
		Help: "Requests being handled right now.",
	})

	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(3 * time.Second) // stands for a slow call
		w.WriteHeader(http.StatusOK)
	})

	mux := http.NewServeMux()
	mux.Handle("/", promhttp.InstrumentHandlerInFlight(inFlight, api))

	// A second port, so that the metrics are not public with the API.
	metrics := http.NewServeMux()
	metrics.Handle("/metrics", promhttp.Handler())
	go func() { log.Fatal(http.ListenAndServe(":9464", metrics)) }()

	log.Fatal(http.ListenAndServe(":8893", mux))
}
```

Each pod has its own gauge, so Prometheus must reach **every pod**, not one of them through a normal Service. A headless Service (`clusterIP: None`) gives a DNS name that lists all pods:

```yaml
scrape_configs:
  - job_name: api
    dns_sd_configs:
      - names: ["api-headless.shop.svc"]
        type: A
        port: 9464
```

The query adds the pods up, smoothed a little because a gauge is only a snapshot:

```promql
sum(avg_over_time(http_requests_in_flight[30s]))
```

## Which one

|                           | Derived from the proxy         | `/metrics` in the application     |
| ------------------------- | ------------------------------ | --------------------------------- |
| Application change        | none                           | library, endpoint, extra port     |
| Exactness                 | average, after requests finish | exact at the moment of the scrape |
| Delay                     | scrape, plus the query window  | scrape, plus a short smoothing    |
| Sees traffic              | only what passes the proxy     | all that reaches the application  |
| Other facts about the app | none                           | anything you add                  |

**Derive it from the proxy when**

- all traffic goes through the proxy;
- requests are short, seconds rather than minutes;
- a delay of under a minute or so in scaling is acceptable;
- you would rather not change the application.

**Add `/metrics` when**

- requests run long or stream, such as answers of a real language model: the proxy would report them far too late;
- work arrives another way, such as from a queue or from other services inside the cluster;
- you need what only the application knows: time and errors of its dependencies, rejected requests, queue length;
- you need to see each pod, for example to find one that is overloaded.

A service often starts with the first and adds `/metrics` later for the other reasons. The autoscaler only needs its query changed.

## Telling KEDA

This is the same for both options; only `query` differs.

```yaml
apiVersion: keda.sh/v1alpha1
kind: ScaledObject
metadata:
  name: api
  namespace: shop
spec:
  scaleTargetRef:
    name: api # the Deployment
  minReplicaCount: 2
  maxReplicaCount: 10
  advanced:
    horizontalPodAutoscalerConfig:
      behavior:
        scaleDown: # scale down slowly, so that pods do not come and go
          stabilizationWindowSeconds: 120
          policies:
            - type: Pods
              value: 2
              periodSeconds: 60
  triggers:
    - type: prometheus
      metadata:
        serverAddress: http://prometheus.observability.svc:9090
        query: sum(rate(traefik_service_request_duration_seconds_sum{service=~"shop-api-.*"}[1m]))
        threshold: "20" # requests in flight per pod
```

Two things to watch:

- **A query that matches nothing looks like no traffic.** Check the label values in Prometheus before trusting it.
- **Your deployment tool must not reset the number of pods.** If it sets `replicas` on every deployment, it undoes the autoscaler. In Terraform, ignore changes to that field.

## Making the target configurable

The target is the number you will tune, so it should not need a code change. With Terraform, declare a variable:

```hcl
variable "in_flight_per_pod" {
  type    = number
  default = 20
}
# in the ScaledObject trigger
threshold = tostring(var.in_flight_per_pod)
```

Terraform reads any environment variable named `TF_VAR_<name>`, so a pipeline only has to set it:

```sh
TF_VAR_in_flight_per_pod=30 terraform apply
```

```yaml
# GitHub Actions, from a repository variable. Without "|| 20", an unset variable
# becomes an empty string, which is not a number, and Terraform fails.
env:
  TF_VAR_in_flight_per_pod: ${{ vars.IN_FLIGHT_PER_POD || 20 }}
```

```groovy
// Jenkins
environment {
  TF_VAR_in_flight_per_pod = '30'
}
```

It is read when Terraform applies, not by the running pods: a new value takes effect on the next deployment. Set it on every run, because a run without it goes back to the default.

Choose it together with your limits. It must be well below what one pod accepts, and a limit on requests in flight in front of the pods caps how far scaling can go: with 200 allowed by the proxy, a target of 30 never asks for more than 7 pods.

## Example: the chat service of this repository

It takes Option 1: all its traffic passes Traefik, and a reply takes 0.5 to 5 seconds. A real model taking half a minute or streaming would be the reason to switch.

| Setting      | Value                                                     |
| ------------ | --------------------------------------------------------- |
| Pods         | 2 to 10                                                   |
| Target       | 20 requests in flight per pod, `TF_VAR_in_flight_per_pod` |
| Query window | 1 minute                                                  |
| Scale down   | after 2 minutes of low load, at most 2 pods a minute      |
| Where        | `infra/terraform/modules/app/main.tf`                     |
| Load test    | `task test:load`                                          |

## References

- [Traefik: metrics](https://doc.traefik.io/traefik/reference/install-configuration/observability/metrics/)
- [KEDA: Prometheus scaler](https://keda.sh/docs/latest/scalers/prometheus/)
- [Kubernetes: horizontal pod autoscaling](https://kubernetes.io/docs/concepts/workloads/autoscaling/horizontal-pod-autoscale/)
- [Prometheus: DNS service discovery](https://prometheus.io/docs/prometheus/latest/configuration/configuration/#dns_sd_config)
