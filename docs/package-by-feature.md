# Package by Feature in Go

Group code by what it is about, not by what kind of code it is. Everything for one domain lives in one package.

```
By layer                        By feature

internal/                       internal/
  handlers/                       order/
    order.go                        order.go        # domain types
    user.go                         handler.go      # HTTP
  repositories/                     service.go      # business logic, if needed
    order.go                        repository.go   # database
    user.go                       user/
  models/                           user.go
    order.go                        handler.go
    user.go                         repository.go
```

## Where is the `modules` directory?

In NestJS we usually have `src/modules/`, with one directory per domain:

```
src/
  modules/
    order/
      order.controller.ts
      order.service.ts
      order.module.ts
    user/
```

`src` holds the source code, and `modules` separates the domains from everything else in it.

A Go project usually has an `internal/` directory instead. It is not only a naming habit: the Go toolchain enforces it. A package inside `internal/` can be imported only by code under the directory that contains `internal/`. At the root of a project, that means your own project and nobody else.

This matters because anyone can import a public Go package of your project. Once they do, changing it can break their code. Keeping packages in `internal/` leaves you free to rename and restructure them.

The domains then sit directly in `internal/`, so `internal/order` plays the role of `src/modules/order`. Adding `internal/modules/order` would only make every import path longer. Some projects do add such a directory to separate many domains from the shared packages, and that works too.

There is also no `order.module.ts`: Go has no module declarations like NestJS. A package is just a directory, and the program that starts the server connects the packages. (In Go, "module" means the whole project, the one described by `go.mod`.)

## The difference from NestJS and similar frameworks

In Go, a directory is one package. Files are only a way to organize it:

- Name files `handler.go`, not `order.handler.go`. The package already says `order`.
- Callers read the package name with the type, so write `order.Repository`, not `order.OrderRepository`.
- Files of a package see everything in it. The compiler does not stop a handler from querying the database; that boundary is kept by convention and code review.

## Where interfaces go

Declare an interface where it is used, not where it is implemented. A type satisfies it just by having the methods, so the implementation never mentions it.

`order/order.go`:

```go
package order

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("order not found")

type Order struct {
	ID    string
	Total int
}

// Repository is what the handler needs from storage.
type Repository interface {
	Find(ctx context.Context, id string) (Order, error)
}
```

`order/repository.go`:

```go
package order

import "context"

// MemoryRepository is a Repository. A database one would look the same from outside.
type MemoryRepository struct {
	orders map[string]Order
}

func NewMemoryRepository(orders map[string]Order) *MemoryRepository {
	return &MemoryRepository{orders: orders}
}

func (r *MemoryRepository) Find(_ context.Context, id string) (Order, error) {
	found, ok := r.orders[id]
	if !ok {
		return Order{}, ErrNotFound
	}

	return found, nil
}
```

`order/handler.go`:

```go
package order

import (
	"encoding/json"
	"errors"
	"net/http"
)

// RegisterRoutes adds the endpoints of this feature.
func RegisterRoutes(mux *http.ServeMux, orders Repository) {
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		found, err := orders.Find(r.Context(), r.PathValue("id"))
		if errors.Is(err, ErrNotFound) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(found)
	})
}
```

The program that starts the server connects the parts:

```go
mux := http.NewServeMux()
order.RegisterRoutes(mux, order.NewMemoryRepository(nil))
```

A test passes its own `Repository` instead.

## Do you need a service layer?

Not by default. Add `service.go` when there is logic worth testing without HTTP, or when something else, such as a queue consumer or a command, needs the same logic. A handler that only reads and writes does not need one.

Continuing the example, say large orders get a discount. That rule has nothing to do with HTTP, so it moves into a service.

| File            | Knows about                                  |
| --------------- | -------------------------------------------- |
| `handler.go`    | HTTP: reading the request, choosing a status |
| `service.go`    | the business rules                           |
| `repository.go` | the database                                 |

`order/service.go`:

```go
package order

import "context"

const (
	discountFrom    = 100
	discountPercent = 10
)

// Service holds the business rules of orders.
type Service struct {
	orders Repository
}

func NewService(orders Repository) *Service {
	return &Service{orders: orders}
}

// Find returns an order with its discount applied.
func (s *Service) Find(ctx context.Context, id string) (Order, error) {
	found, err := s.orders.Find(ctx, id)
	if err != nil {
		return Order{}, err
	}

	if found.Total >= discountFrom {
		found.Total -= found.Total * discountPercent / 100
	}

	return found, nil
}
```

The handler then depends on the service instead of the repository. In `handler.go`, only these lines change:

```go
func RegisterRoutes(mux *http.ServeMux, orders *Service) {
```

and the program that starts the server builds one more part:

```go
repository := order.NewMemoryRepository(nil)
order.RegisterRoutes(mux, order.NewService(repository))
```

The handler still calls `orders.Find` and still maps `ErrNotFound` to a 404. The service returns plain Go values and errors, never status codes, so anything can call it.

`Repository` stays an interface, now used by the service. The service itself can be a concrete type: a test gives it a fake repository and needs no fake service.

## When features depend on each other

Go forbids import cycles, so `order` and `user` cannot import each other. Let one of them declare a small interface for what it needs from the other, and connect them where the program starts.

## What stays outside

Code that is not about one domain keeps its own package, for example `config`, `logging` or the client of an external service.

## Example

In this repository, `internal/chat` holds the types (`chat.go`), the endpoints (`handler.go`), the logic (`service.go`) and the MongoDB repository (`repository.go`) of the chat feature. The fake LLM (`internal/llm`), configuration and logging stay outside it.

## Reference

- [Go code review comments: interfaces](https://go.dev/wiki/CodeReviewComments#interfaces)
