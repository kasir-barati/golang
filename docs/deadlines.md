# Deadlines in Go: Chi, Huma and the MongoDB Driver

A deadline set for an HTTP request can silently replace the timeout of your database client. This page explains why, and how to set limits that do what you expect.

> **The trap.** A long deadline on every request, such as `middleware.Timeout(5 * time.Minute)`, makes a shorter `SetTimeout(3 * time.Second)` on the MongoDB client **useless**. The driver ignores `SetTimeout`, and a stuck query can run for 5 minutes. Nothing fails at compile time or at startup, and nothing is logged.
>
> **The fix.** Cap whole requests at the load balancer (reverse proxy), not with a deadline in the application, and give each dependency its own limit.

## The context carries the deadline

A `context.Context` is passed from each function to the next. It can carry two things that stop work:

- **A deadline:** "stop at this time".
- **A cancellation:** "stop now".

Both travel down to everything that receives the context, or a context made from it. A child can shorten its parent's deadline, never extend it.

```
request context -> handler -> service -> database call
```

Cancelling does not interrupt a function by force. The code has to watch `ctx.Done()`, as database drivers and HTTP clients do.

## What limits a request by default

| Who                   | Limit                                                                    |
| --------------------- | ------------------------------------------------------------------------ |
| Go's `net/http`       | none for the handler                                                     |
| `Server.WriteTimeout` | closes the connection, but does not cancel the context                   |
| Chi                   | none, unless you add `middleware.Timeout`                                |
| Huma                  | 5 seconds to read the request body by default, not to produce a response |
| The client            | whatever it chose; Go's default client and plain `curl` wait forever     |

When a client gives up and closes the connection, `net/http` cancels the request context. That is a cancellation, not a deadline.

Chi's `middleware.Timeout` adds a deadline to the request context. It does not stop the handler: it answers `504` only after the handler returns, and only if the handler wrote nothing before.

## How the MongoDB driver decides

The driver (v2) has a client-wide timeout:

```go
options.Client().ApplyURI(uri).SetTimeout(3 * time.Second)
```

It is a default. [The documentation](https://pkg.go.dev/go.mongodb.org/mongo-driver/v2/mongo/options#ClientOptions.SetTimeout) says: "Timeout will only be honored if there is no deadline on the operation Context."

| The context has                       | A database operation is limited by                           |
| ------------------------------------- | ------------------------------------------------------------ |
| no deadline, `SetTimeout(3s)`         | 3 seconds                                                    |
| a 5 minute deadline, `SetTimeout(3s)` | 5 minutes                                                    |
| a 1 second deadline, `SetTimeout(3s)` | 1 second                                                     |
| no deadline, no `SetTimeout`          | no overall limit; finding a server gives up after 30 seconds |

**So a generic middleware that gives every request 5 minutes also gives every database call 5 minutes.** The short `SetTimeout` is still in your code, and looks like it protects you, but it has no effect.

It is the driver that makes this choice, not the Go language: a deadline on the context counts as the caller saying how long _this_ operation may take, and `SetTimeout` is only what applies when the caller said nothing. A library that handles timeouts differently may behave differently, so check its documentation.

## See it happen

Nothing listens on port 1, so each query runs into a limit. The two servers differ only in the middleware.

```go
package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func main() {
	client, err := mongo.Connect(options.Client().
		ApplyURI("mongodb://127.0.0.1:1").
		SetTimeout(time.Second))
	if err != nil {
		log.Fatal(err)
	}
	orders := client.Database("shop").Collection("orders")

	count := func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		_, err := orders.CountDocuments(ctx, bson.D{})
		if mongo.IsTimeout(err) {
			return nil, huma.Error503ServiceUnavailable("database timed out")
		}

		return nil, err
	}

	plain := chi.NewRouter()
	huma.Get(humachi.New(plain, huma.DefaultConfig("Plain", "1")), "/orders", count)

	capped := chi.NewRouter()
	capped.Use(middleware.Timeout(5 * time.Second))
	huma.Get(humachi.New(capped, huma.DefaultConfig("Capped", "1")), "/orders", count)

	go func() { log.Fatal(http.ListenAndServe("127.0.0.1:8881", plain)) }()
	log.Fatal(http.ListenAndServe("127.0.0.1:8882", capped))
}
```

```sh
curl -w ' %{time_total}s\n' http://127.0.0.1:8881/orders   # 503 after 1s
curl -w ' %{time_total}s\n' http://127.0.0.1:8882/orders   # 503 after 5s
```

## A setup that works

1. **Limit each dependency.** `SetTimeout` for MongoDB, and `context.WithTimeout` around calls that have no option of their own, such as a slow third-party API.
2. **Do not put a deadline on every request** if you rely on a client-wide default such as `SetTimeout`.
3. **Cap whole requests in the load balancer.** When it gives up, it closes its connection to the application, which **cancels** the request context **without adding a deadline**. `SetTimeout` keeps working.

| Cap on a whole request       | What the context gets | `SetTimeout`      |
| ---------------------------- | --------------------- | ----------------- |
| `middleware.Timeout` in Chi  | a deadline            | **ignored**       |
| timeout in the load balancer | a cancellation        | **still applies** |

Set the load balancer's limit above what a healthy request can take, so that the dependency limits are reached first and the application can say what failed.

With Traefik, the setting is `responseHeaderTimeout` of a servers transport. It limits how long Traefik waits for the response to start:

```yaml
http:
  services:
    api:
      loadBalancer:
        serversTransport: capped
        servers:
          - url: "http://api:8080"
  serversTransports:
    capped:
      forwardingTimeouts:
        responseHeaderTimeout: "30s"
```

The client gets a `504`, and the application sees `context canceled`. A response that has already started, such as a stream, is not cut off by this setting. In Kubernetes it is the `ServersTransport` resource.

The proxy only protects requests that go through it. Calls from elsewhere rely on the limits of step 1.

## What cancelling a request does, and does not do

**Go does not wait for one request to end before serving the next.** Each request runs in its own goroutine, so a slow one does not block the others.

What a cancelled request gives back is:

- its goroutine;
- what that goroutine holds, such as a database connection or one of the slots of a concurrency limit (for example, one of 100 requests allowed at once);
- the work it was doing, such as a query or a call to another service.

> **All of this happens only if the code watches its context.** Cancelling is a request to stop, not a forced stop. Code that loops, sleeps or calls something without passing `ctx` runs on, and keeps its goroutine and its slot, even though the client already has its answer.

```go
// Ignores cancellation: sleeps the full minute.
time.Sleep(time.Minute)

// Watches the context: returns as soon as the request is cancelled.
select {
case <-ctx.Done():
	return ctx.Err()
case <-time.After(time.Minute):
}
```

A write that was already sent to the database may still happen. Cancellation means you stopped waiting, not that nothing changed.

## In this repository

The chat service has no request timeout middleware. It limits the database with `SetTimeout` (`cmd/server/database.go`) and the language model with its own deadline (`internal/chat/service.go`). Traefik gives up on a response after 30 seconds (`infra/terraform/modules/app/main.tf`).

## References

- [Go blog: context](https://go.dev/blog/context)
- [MongoDB Go driver: limit server execution time](https://www.mongodb.com/docs/drivers/go/current/connect/connection-options/csot/)
- [Chi: `middleware.Timeout`](https://pkg.go.dev/github.com/go-chi/chi/v5/middleware#Timeout)
- [Traefik: ServersTransport](https://doc.traefik.io/traefik/reference/routing-configuration/http/load-balancing/serverstransport/)
