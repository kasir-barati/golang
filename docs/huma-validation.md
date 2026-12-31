# Request Validation with Huma

[Huma](https://huma.rocks) is a Go library for HTTP APIs. You describe a request as a Go struct, and Huma builds both the validation and the OpenAPI spec from it, so the two stay in step.

## Struct tags

The text in backticks after a field is a struct tag: metadata that libraries read at run time.

```go
Email string `json:"email" format:"email" doc:"Where we send the receipt"`
```

Go itself does nothing with it. `encoding/json` reads `json`, and Huma reads that and its own tags.

## Example

```go
package main

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
)

type CreateOrderInput struct {
	Shop   string `path:"shop" maxLength:"20"`
	DryRun bool   `query:"dryRun"`
	Limit  int    `query:"limit" default:"20" minimum:"1" maximum:"100"`
	Body   struct {
		Email    string `json:"email" format:"email" doc:"Where we send the receipt"`
		Quantity int    `json:"quantity" minimum:"1"`
		Size     string `json:"size" enum:"small,large"`
		Coupon   string `json:"coupon,omitempty" pattern:"^[A-Z]{4}$"`
	}
}

type CreateOrderOutput struct {
	Body struct {
		Quantity int `json:"quantity"`
	}
}

func createOrder(_ context.Context, input *CreateOrderInput) (*CreateOrderOutput, error) {
	output := &CreateOrderOutput{}
	output.Body.Quantity = input.Body.Quantity

	return output, nil
}

func main() {
	mux := http.NewServeMux()
	api := humago.New(mux, huma.DefaultConfig("Shop", "1.0.0"))
	huma.Post(api, "/shops/{shop}/orders", createOrder)

	_ = http.ListenAndServe("127.0.0.1:8888", mux)
}
```

The spec is then served at `/openapi.json` and the documentation at `/docs`.

```sh
curl -X POST http://127.0.0.1:8888/shops/books/orders \
  -H 'Content-Type: application/json' \
  -d '{"email": "nope", "quantity": 0, "size": "medium"}'
```

The answer is a `422` that lists all three problems. The handler does not run.

## Where a value comes from

| Tag      | Source         | Required unless you say otherwise |
| -------- | -------------- | --------------------------------- |
| `path`   | the URL path   | always                            |
| `query`  | the query      | no                                |
| `header` | request header | no                                |
| `cookie` | cookie         | no                                |
| `json`   | the body       | yes                               |

A body field becomes optional with `omitempty`, `omitzero` or `required:"false"`. A query, header or cookie value becomes required with `required:"true"`.

## Common validation tags

| Tag                      | Meaning                         | Example                           |
| ------------------------ | ------------------------------- | --------------------------------- |
| `minLength`, `maxLength` | length of a string              | `minLength:"1"`                   |
| `minimum`, `maximum`     | range of a number, inclusive    | `maximum:"100"`                   |
| `pattern`                | regular expression              | `pattern:"^[0-9a-f]{24}$"`        |
| `format`                 | well-known shape                | `format:"email"`                  |
| `enum`                   | one of a list                   | `enum:"small,large"`              |
| `minItems`, `maxItems`   | length of a list                | `maxItems:"20"`                   |
| `default`                | value used when none is sent    | `default:"20"`                    |
| `doc`, `example`         | documentation only, no checking | `doc:"Where we send the receipt"` |

Add `^` and `$` to a `pattern` that must match the whole value. Without them, a match anywhere in the string is enough.

## What it does not do

- **No sanitization.** Huma rejects bad input; it does not trim, escape or otherwise clean what it accepts. `minLength:"1"` lets a single space through.
- **No business rules.** Tags check the shape of a value, not whether the order exists or the coupon is still valid. Check that in your code and return an error such as `huma.Error404NotFound`.

For rules tags cannot express, a type can implement Huma's `Resolver` interface to add its own checks.

## Example in a real project

The chat service in this repository validates its input this way (`internal/chat/handler.go`): an optional `chatId` must look like a MongoDB ObjectID, and `message` must not be empty.

## References

- [Request validation](https://huma.rocks/features/request-validation/)
- [Request inputs](https://huma.rocks/features/request-inputs/)
- [Request resolvers](https://huma.rocks/features/request-resolvers/)
