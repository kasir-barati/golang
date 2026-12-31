# Rate Limiting per User: the Whole Backend or Each Endpoint

A rate limit caps how many requests are accepted in a given time. Requests above it are refused with `429 Too Many Requests`.

This page compares two strategies. **Both count each user separately.** They differ in what one user's limit covers:

1. **The whole backend:** one limit per user, shared by all endpoints.
2. **Each endpoint:** a separate limit per user for every endpoint.

An endpoint is a method and a path: `GET /orders` and `POST /orders` are two endpoints.

## Rate and burst

Most limiters work like a bucket of tokens. Each request takes one, and tokens are added back at a steady rate.

- **Rate:** how fast tokens come back, such as 10 per minute.
- **Burst:** how many the bucket holds, so how many requests may arrive at once.

With a rate of 10 per minute and a burst of 5, a quiet user can send 5 requests at once, and then one more every 6 seconds.

## Strategy 1: one limit per user for the whole backend

Every request of a user takes from the same bucket, whatever the endpoint.

```
limit: 100 per minute for each user, all endpoints together

Alice sends at once:  70 x GET /products  +  30 x POST /orders   all accepted
then:                 1 x GET /products                          429
Bob sends:            1 x GET /products                          accepted
```

**Use it when**

- you want a baseline: no single client should use up your capacity;
- you sell usage in tiers, such as 1,000 requests an hour on a free plan;
- you do not yet know which endpoints are expensive.

**Good:** one number to choose and explain, and new endpoints are covered from the start.

**Bad:** all requests weigh the same. A limit high enough for cheap reads is far too high for a login or a costly job.

## Strategy 2: a limit per user for each endpoint

Each endpoint has its own bucket for each user.

```
limits, per user:  POST /login   5 per minute
                   GET /search   30 per minute

Alice sends:  6 x POST /login    5 accepted, then 429
              1 x GET /search    accepted
```

**Use it when** an endpoint is:

- **sensitive:** login or password reset, where many attempts mean someone is guessing;
- **expensive:** reports, exports, search, or calls to a paid service such as a language model;
- **risky to repeat:** creating orders, sending emails or text messages.

**Good:** each limit matches the cost, and using up one endpoint does not block the others.

**Bad:** more numbers to maintain, and a user's total grows with every endpoint. With 100 requests a minute on each of 20 endpoints, one user can send 2,000.

## Which one

| Per user, for           | the whole backend            | each endpoint                 |
| ----------------------- | ---------------------------- | ----------------------------- |
| Answers                 | how much may one client use? | how often may this be done?   |
| Protects                | overall capacity             | one costly or sensitive thing |
| New endpoint            | covered                      | needs its own limit           |
| Total one user can send | fixed                        | grows with the endpoints      |

Large APIs usually combine them: **a limit per user for the whole backend, plus lower limits per user on the few endpoints that need one.** A request must pass both.

```
request -> user's limit for the whole backend -> user's limit for this endpoint -> application
```

If you only build one, build the one for the whole backend. Add an endpoint limit when you can name the reason for it.

A request refused by the endpoint limit has already taken a token from the whole-backend limit. A client that keeps hammering one endpoint can therefore use up its whole allowance.

## Who is "the user"?

| Counted by       | Works when                 | Watch out for                                                       |
| ---------------- | -------------------------- | ------------------------------------------------------------------- |
| IP address       | there is no authentication | people behind one office network share it; an attacker can use many |
| API key or token | clients must authenticate  | check the key before trusting it, or a client invents new ones      |
| User ID          | users sign in              | needs authentication before the limiter                             |

Behind another load balancer, every request may seem to come from the balancer's address, so all users share one bucket. The limiter then has to read the client's address from the `X-Forwarded-For` header, trusting only the hops you control.

## Rate limit, in-flight limit and circuit breaker

A rate limit is one of three protections that are often used together. Each answers a different question.

| Protection      | Question it asks                               | Refuses with | Usually counted             |
| --------------- | ---------------------------------------------- | ------------ | --------------------------- |
| Rate limit      | how many requests has this user sent lately?   | `429`        | per user                    |
| In-flight limit | how many requests are unfinished right now?    | `429`        | all users together          |
| Circuit breaker | are the requests we pass on failing?           | `503`        | per route, all users together |

They cover for one another:

- A rate limit does not notice that the backend became slow. 200 requests a second that each take 10 seconds pile up to 2,000 unfinished ones. The **in-flight limit** stops that.
- An in-flight limit does not notice that requests fail quickly: they never pile up. The **circuit breaker** stops sending them.
- Neither of those two is fair between users. The **rate limit** is.

A circuit breaker has three states. **Closed:** requests pass and failures are counted. **Open:** too large a share failed, and every request is refused without reaching the application. **Recovering:** a growing share is let through, and a failure opens it again. Because it looks at a share and not a count, one failure when there is hardly any traffic is 100% and can open it.

A request meets them in order, and the first refusal ends it:

```
request -> rate limit -> in-flight limit -> circuit breaker -> application
              429              429                503
```

So the order matters:

- A request refused by the in-flight limit **has already used up** part of the user's rate limit.
- A refusal by one of the two limits never reaches the circuit breaker, so it does not count as a failure.

## Setting it up with Traefik

The example is the chat service of this repository, on Kubernetes. It has `POST /api/v1/chats`, which calls a language model, and `GET /api/v1/chats`, which only reads. All of it is in `infra/terraform/modules/app/main.tf`. There are no users to sign in, so rate limits count per client IP, which is Traefik's default.

### CRD: Custom Resource Definition

**CRD** stands for **Custom Resource Definition**. Kubernetes knows kinds such as `Deployment` and `Service`. A CRD teaches it a new one. Traefik's CRDs add `IngressRoute`, `Middleware`, `ServersTransport` and a few others. Without them the cluster rejects those objects, and `terraform plan` fails.

A CRD only describes a kind of object. It runs nothing: Traefik reads the objects and does the work.

```
CRD "Middleware"               the definition      installed once per cluster
  └─ Middleware "rate-limit"   an object of it     written by the application
       └─ Traefik              reads it and limits requests
```

#### Where this repository gets them

It keeps a copy of Traefik's definitions file, [the one of Traefik v3.6.8](https://raw.githubusercontent.com/traefik/traefik/v3.6.8/docs/content/reference/dynamic-configuration/kubernetes-crd-definition-v1.yml), as `infra/terraform/local/1-cluster/files/traefik-crds.yaml`. Terraform applies it before `2-app` creates any of the objects:

```hcl
resource "terraform_data" "traefik_crds" {
  triggers_replace = [kind_cluster.this.id, filesha256("${path.module}/files/traefik-crds.yaml")]

  provisioner "local-exec" {
    command = <<-EOT
      kubectl apply --server-side -f "${path.module}/files/traefik-crds.yaml" &&
        kubectl wait --for=condition=established --timeout=60s -f "${path.module}/files/traefik-crds.yaml"
    EOT

    environment = {
      KUBECONFIG = kind_cluster.this.kubeconfig_path
    }
  }
}
```

`--server-side` is needed because the definitions are too large for the annotation that a plain `kubectl apply` adds. The file is downloaded by a task, which records the version:

```yaml
traefik:crds:
  vars:
    TRAEFIK_VERSION: v3.6.8
    FILE: infra/terraform/local/1-cluster/files/traefik-crds.yaml
  cmds:
    - curl -sSfL -o {{.FILE}}.tmp https://raw.githubusercontent.com/traefik/traefik/{{.TRAEFIK_VERSION}}/docs/content/reference/dynamic-configuration/kubernetes-crd-definition-v1.yml
    - mv {{.FILE}}.tmp {{.FILE}}
```

The file is committed, so building the cluster does not depend on fetching it, and an upgrade shows as a diff you can review. To upgrade, change `TRAEFIK_VERSION` and the Traefik image together, run `task traefik:crds`, and commit the result. A cloud platform with its own Traefik already has the definitions.

#### Do not use the `traefik-crds` chart

A **Helm chart** is a package of Kubernetes manifests. Traefik published `traefik-crds`, a chart with only these definitions. **The chart is deprecated.** The CRDs themselves are not: only this way of packaging them.

- [Deprecation notice](https://github.com/traefik/traefik-helm-chart/pull/1617), released in [v38.0.2](https://github.com/traefik/traefik-helm-chart/releases/tag/v38.0.2) (January 2026). The chart was removed from the repository in May 2026. Old versions can still be downloaded, but get no updates.

Instead, either:

- apply the definitions file of your Traefik version, as above; or
- if you install Traefik with its main `traefik` chart, use the definitions [that chart ships](https://github.com/traefik/traefik-helm-chart/tree/master/traefik/crds). Helm installs them the first time and never upgrades them, so upgrades are up to you.

### The protections in this repository

Each is one `Middleware` object, attached to a route by name.

```
request
  -> rate-limit        429   200 a second, burst 400, per client IP      parent route
  -> in-flight-header        sets the header in-flight counts by         parent route
  -> in-flight         429   200 unfinished                              parent route
  -> circuit-breaker   503   over 30% failing                            each child route
  -> retry                   GET only, when no pod received the request  GET route
  -> pod               503   100 unfinished per pod (in the service)
```

A retried request counts once against the limits, because retrying happens after them.

The two `429` answers differ in their text: `Too Many Requests` is the rate limit, `max connections reached` is the in-flight limit.

The in-flight limit of 200 caps the total however many pods run: 10 pods could take 1,000, but Traefik passes on only 200.

#### Why in-flight counts by `X-Limit-In-Flight`

The 200 is meant for **all clients together**. But unless told otherwise, Traefik keeps a separate in-flight count for each value of the `Host` header. Browsers and HTTP libraries always send it, normally with the right name. It is still the client's text: `curl -H 'Host: anything'` sends what it likes, and these routes accept any host. Each new value gets a new count of 200, so a client that varies it has no limit.

So the limit counts by a header that **Traefik itself** sets to a fixed value, which puts every request into one count:

```
client  ->  Traefik: set "X-Limit-In-Flight: all"  ->  in-flight counts by X-Limit-In-Flight
```

```hcl
in-flight-header = { headers = { customRequestHeaders = { X-Limit-In-Flight = "all" } } }
in-flight        = { inFlightReq = { amount = 200, sourceCriterion = { requestHeaderName = "X-Limit-In-Flight" } } }
```

- **The client does nothing.** Whatever it sends under that name is overwritten.
- **Both middlewares are needed, in this order.** Counting by the header without setting it would let the client choose the value, and so the count, again.
- **`Host` is left as it was,** so the application and your logs still see what the client sent.
- **The name is our own choice,** not a standard.

Matching the host in the route, such as ``Host(`api.example.com`)``, is **not** enough instead. Other names get `404`, but `API.EXAMPLE.COM` and `api.example.com:1234` match the route and are each counted separately.

`task test:policies` checks this by giving every request its own `Host` and its own `X-Limit-In-Flight`.

### Why the limits sit on a parent route

Traefik keeps a counter **per route**: the same middleware on two routes counts twice. `GET` needs its own route, because only `GET` is retried. So the limits sit on a **parent route**, and the routes that choose by method are **child routes** under it (Traefik 3.6 or later):

```
IngressRoute "app"                 rate-limit, in-flight-header, in-flight   <- every request
  └─ IngressRoute "app-by-method"
       ├─ GET  route               circuit-breaker, retry
       └─ other methods            circuit-breaker
```

### The limit for the whole backend

This is what the repository has. The middleware:

```hcl
rate-limit = { rateLimit = { average = 200, burst = 400 } }   # per second
```

and the parent route that carries it, which has no service of its own:

```hcl
spec = {
  entryPoints = ["web"]
  routes = [{
    kind        = "Rule"
    match       = "PathPrefix(`/`)"
    middlewares = [{ name = "rate-limit" }, { name = "in-flight-header" }, { name = "in-flight" }]
  }]
}
```

The child route object points to it:

```hcl
spec = {
  parentRefs = [{ name = "app" }]
  routes     = [ /* one per group of endpoints */ ]
}
```

### A limit on one endpoint

The repository does not have this one. To allow each client 10 messages a minute, add a middleware to `local.middlewares`:

```hcl
post-rate-limit = { rateLimit = { average = 10, period = "1m", burst = 5 } }
```

and a child route to `local.routes`:

```hcl
{ match = "PathPrefix(`/api/v1/chats`) && Method(`POST`)", middlewares = ["post-rate-limit", "circuit-breaker"] },
```

Traefik prefers the longer rule, so `POST /api/v1/chats` takes this route and everything else stays as it was. The whole-backend limit still applies, because this is a child of the same parent. The new route also gets its own circuit breaker.

Apply it, then send 8 messages at once:

```sh
task dev:start
seq 8 | xargs -P 8 -I{} curl -s -o /dev/null -w '%{http_code}\n' \
  -H 'Content-Type: application/json' -d '{"message":"hello"}' \
  http://localhost:8080/api/v1/chats
```

Five answer `200` and three `429`. `GET /api/v1/chats` still answers `200`.

## Things to know

- **Several proxies count separately.** With 3 Traefik replicas, a client can get about 3 times the limit. A shared count needs a store: Traefik's `rateLimit` can use Redis.
- **Only the proxy enforces it.** Requests that reach the application another way are not limited.
- **Load tests come from one address.** A low per-client limit refuses most of the test before it stresses anything.
- **Tell clients when to come back.** Traefik adds a `Retry-After` header to its `429` answers.

## References

- [Traefik: RateLimit](https://doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/ratelimit/)
- [Kubernetes: custom resources](https://kubernetes.io/docs/concepts/extend-kubernetes/api-extension/custom-resources/)
- [Traefik: Headers](https://doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/headers/)
- [Traefik: InFlightReq](https://doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/inflightreq/)
- [Traefik: CircuitBreaker](https://doc.traefik.io/traefik/reference/routing-configuration/http/middlewares/circuitbreaker/)
- [Traefik: multi-layer routing](https://doc.traefik.io/traefik/reference/routing-configuration/http/routing/multi-layer-routing/)
- [MDN: 429 Too Many Requests](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Status/429)
