# Ingress vs. IngressRoute

Both tell a reverse proxy which requests go to which service in Kubernetes.

- `Ingress` is the Kubernetes standard. Many controllers understand it, Traefik included.
- `IngressRoute` is Traefik's own custom resource. Only Traefik understands it.

## Differences

- **Portability.** `Ingress` can move to another controller, although controller-specific annotations do not move with it. `IngressRoute` ties you to Traefik.
- **Setup.** `Ingress` is built into Kubernetes. `IngressRoute` needs Traefik's custom resource definitions installed first.
- **Matching.** `Ingress` matches on host and path. `IngressRoute` can also match on method, headers and more.
- **Configuration.** With `Ingress`, Traefik features are set through annotations. With `IngressRoute`, they are fields of the resource.
- **Load balancing.** With `Ingress`, Traefik uses weighted round robin. `IngressRoute` lets you choose the strategy, such as `p2c`.

Traefik middlewares work with both.

## When to use which

Use `Ingress` when host and path routing is enough, you want to keep the option of changing controllers, and requests cost roughly the same.

Use `IngressRoute` when you are committed to Traefik and need something `Ingress` cannot express: another balancing strategy, finer matching or weighted traffic splitting.

## Round robin and p2c

Round robin gives each pod the same number of requests. That is even only if requests take about the same time.

`p2c` (power of two choices) picks two pods at random and sends the request to the less busy one. It helps when request durations vary widely.

## This project

The chat service uses `Ingress` for now. It is enough to route traffic and apply middlewares.

Its requests spend most of their time waiting for a (fake) LLM, and that time varies. Round robin can therefore leave one pod holding many more unfinished requests than another. We might switch to `IngressRoute` later to:

- balance with `p2c`;
- apply retries to `GET` only by matching on the method, since retrying `POST` could store a message twice.

Before switching, measure in-flight requests per pod under load. If the pods stay close to each other, there is little to gain.

## References

- [Kubernetes Ingress](https://kubernetes.io/docs/concepts/services-networking/ingress/)
- [Traefik IngressRoute](https://doc.traefik.io/traefik/reference/routing-configuration/kubernetes/crd/http/ingressroute/)
