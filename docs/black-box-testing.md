# Black-box Testing

A black-box test uses an application only the way its clients do. It starts the built application as its own process, talks to it over its public interface, and knows nothing about the code inside.

```
+-----------+      HTTP      +---------------+            +----------+
|   tests   | -------------> |  application  | ---------> | database |
|           | <------------- |  (container)  | <--------- |          |
+-----------+                +---------------+            +----------+
      |                                                         ^
      +------------- reads only what the API cannot show -------+
```

## Where it fits

|                | Unit tests                 | Black-box tests                         |
| -------------- | -------------------------- | --------------------------------------- |
| Runs           | one function or package    | the whole application                   |
| Dependencies   | replaced by fakes          | real, started for the test              |
| Speed          | milliseconds               | seconds, plus the build                 |
| A failure says | which code is wrong        | that developers would notice, not where |
| Good for       | every branch and edge case | main flows and the wiring of parts      |

Keep many unit tests and few black-box tests. Cover the successful flows, and only the failures that matter, such as "a failed request stores nothing". Leave the rest to unit tests.

## Rules

1. **Do not import the application's code.** Declare the request, response and database shapes in the tests. If a test reuses the application's types, a renamed field changes both, and the test still passes although clients and stored data are broken.
2. **Use the public interface.** Read the database directly only for what no endpoint returns.
3. **Test what you ship.** Run the same container image that gets deployed.
4. **Start from nothing.** Use a new database for every run, and remove it afterwards.
5. **Change behavior through configuration.** To test a failing dependency, start the application with a setting it already supports. Do not add code that only tests use.
6. **Wait for readiness, not for time.** Poll a health endpoint instead of sleeping.
7. **Do not depend on leftovers.** A test creates the data it checks.

## Example

The tests only need the address of a running application, taken from the environment. Any language would do; this one is Go.

```go
package tests

import (
	"net/http"
	"os"
	"strings"
	"testing"
)

func TestCreateOrder(t *testing.T) {
	url := os.Getenv("SHOP_TEST_URL")
	if url == "" {
		t.Skip("SHOP_TEST_URL is not set")
	}

	res, err := http.Post(url+"/orders", "application/json", strings.NewReader(`{"quantity": 1}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusCreated {
		t.Fatalf("got status %d", res.StatusCode)
	}
}
```

A script around them does the setup: build the image, create a network, start the database and the application, export the address, run the tests and remove everything, also when a test fails.

## In this repository

- `tests/chat_api_test.go` holds the tests.
- `infra/scripts/test-integration.sh` sets up and cleans up. It starts two copies of the service: a normal one, and one configured so that its fake LLM always fails.
- `task test:integration` runs it, and `task test` runs only the unit tests.

A build tag (`//go:build integration`) keeps these tests out of `task test`.
