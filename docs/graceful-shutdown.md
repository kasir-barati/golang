# Deploying Without Dropping Requests

Replacing a running version takes two things: the platform has to start and stop pods in the right order, and the application has to stop cleanly. This page explains both in Kubernetes, with Go.

## The platform's part: the order of the rollout

A rolling update can be told to start a new pod, wait until it is ready, and only then stop an old one:

```yaml
strategy:
  rollingUpdate:
    maxSurge: 1
    maxUnavailable: 0
minReadySeconds: 5
```

A readiness probe tells Kubernetes when a new pod can serve. This gives you enough pods at all times. It does **not** protect the requests of the pod that is being stopped.

## The gap

When a pod is deleted, Kubernetes does two things [at the same time](https://kubernetes.io/docs/concepts/workloads/pods/pod-termination/):

```
delete pod
  |-> the pod gets SIGTERM                      (immediately)
  |-> the pod is removed from the Service's     (the load balancer notices
      endpoints                                  a moment later)
```

If the application closes its port at once, the load balancer can still send it a request, and the client gets a `502`. More new pods do not help, because the request went to the old one. Blue-green deployments have the same gap when traffic is switched, so the old version has to stay up for a moment there too.

## The fix: wait before SIGTERM

A `preStop` hook runs before SIGTERM. A hook that only sleeps keeps the pod serving while the load balancer is updated:

```
delete pod -> load balancer is being updated ...... done
           -> preStop sleep: the pod still accepts requests ...... SIGTERM
                                                  then: finish in-flight, exit
```

The sleep tells the load balancer nothing. Deleting the pod is what takes it out of rotation; the sleep only gives that time to happen.

**How long?** It is not about how long requests take. It only has to cover how long the load balancer takes to notice. No signal says "I stopped sending", so choose a comfortable margin, often 5 to 15 seconds, and test it under load. A large or busy cluster may need more.

Kubernetes has a built-in form:

```yaml
lifecycle:
  preStop:
    sleep:
      seconds: 5
```

If your tooling does not offer it, run a command instead. Minimal images such as distroless have no `sleep` program, so copy one in:

```dockerfile
COPY --from=busybox:1.37-musl /bin/busybox /bin/sleep
```

```yaml
lifecycle:
  preStop:
    exec:
      command: ["/bin/sleep", "5"]
```

## The application's part: finish what it started

On SIGTERM the application should stop accepting connections, finish the requests it has, and exit. Go's `http.Server.Shutdown` does that. Huma and Chi do not do it for you.

```go
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	server := &http.Server{Addr: ":8080", ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()

	// ctx is already done, so the wait for running requests needs its own.
	wait, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	if err := server.Shutdown(wait); err != nil {
		log.Print(err)
	}
}
```

The application must receive the signal. In a Dockerfile, use the exec form, `ENTRYPOINT ["/server"]`. With the shell form, a shell gets the signal and the application may never see it.

## The ceiling: the grace period

`terminationGracePeriodSeconds` (30 by default) starts when the pod is deleted and includes the `preStop` hook. When it ends, the process is killed, finished or not.

```
grace period  >  preStop sleep  +  longest request
```

It is an upper bound, not a waiting time: an idle pod exits as soon as its hook is done.

| Number          | Answers                       | Depends on      |
| --------------- | ----------------------------- | --------------- |
| `preStop` sleep | how fast does routing update? | the cluster     |
| grace period    | how long may a request take?  | the application |

If nobody can say how long a request may take, some will eventually be cut off. Such work belongs in a job queue: accept it, answer at once, and process it where it can be retried.

## Check it

Send requests continuously, restart the deployment with `kubectl rollout restart`, and count the responses that are not successful. Run it more than once: the gap is a race, so one clean run proves little.

## In this repository

A request takes about 16 seconds at most (database 3s, language model 10s, database 3s).

| What               | Where                                                  | Value                  |
| ------------------ | ------------------------------------------------------ | ---------------------- |
| Rolling update     | `infra/terraform/modules/backend/main.tf`              | surge 1, unavailable 0 |
| `preStop` sleep    | same, `pre_stop_seconds`                               | 5s                     |
| Grace period       | same, `termination_grace_period_seconds`               | 30s                    |
| `sleep` program    | `Dockerfile`                                           |                        |
| Finishing requests | `cmd/server/http.go`, `Shutdown`, run by Fx on SIGTERM |                        |
| Check              | `task test:rollout`                                    |                        |

The Terraform provider used here does not offer the built-in `sleep` hook, so the hook runs `/bin/sleep`. An earlier version waited inside the Go service instead. It worked, but the wait belongs to the platform's configuration, not to the application.
