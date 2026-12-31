# Resilient Chat Service

## Verify autoscaling

This shows, with `kubectl` only, that the service adds pods under load and removes them when the load stops. It takes about 10 minutes.

You need the local cluster (`task dev:start`) and Linux, and nothing else sending requests. Run every command from the root of the repository. The load leaves about 12,000 chats in the local database.

### 1. Watch the autoscaler

In a first terminal:

```sh
export KUBECONFIG=$PWD/infra/terraform/local/1-cluster/chat-config
kubectl -n chat get hpa keda-hpa-backend --watch
```

It prints a new line whenever the numbers change. Before you start, `REPLICAS` should be `2`. If it is higher, wait until an earlier load has worn off.

In a second terminal, to see the pods themselves:

```sh
export KUBECONFIG=$PWD/infra/terraform/local/1-cluster/chat-config
kubectl -n chat get deploy backend --watch
```

### 2. Run the load

In a third terminal:

```sh
docker run --rm -i --network host -e BASE_URL=http://localhost:8080 grafana/k6:2.4.0 run --quiet - < tests/load/chat.js
```

[k6](https://k6.io) raises the number of messages in flight to 150 over one minute, holds it for three minutes and lowers it to zero in half a minute. It runs in Docker, so there is nothing to install.

`task test:load` does the same and also prints the number of pods itself.

### 3. What to watch during the run

The first terminal shows lines like these (some left out):

```
NAME               REFERENCE            TARGETS          MINPODS   MAXPODS   REPLICAS
keda-hpa-backend   Deployment/backend   0/20 (avg)       2         10        2
keda-hpa-backend   Deployment/backend   14792m/20 (avg)  2         10        2
keda-hpa-backend   Deployment/backend   31827m/20 (avg)  2         10        3
keda-hpa-backend   Deployment/backend   24730m/20 (avg)  2         10        5
keda-hpa-backend   Deployment/backend   21463m/20 (avg)  2         10        7
keda-hpa-backend   Deployment/backend   0/20 (avg)       2         10        7
keda-hpa-backend   Deployment/backend   0/20 (avg)       2         10        5
keda-hpa-backend   Deployment/backend   0/20 (avg)       2         10        3
keda-hpa-backend   Deployment/backend   0/20 (avg)       2         10        2
```

| Column     | Meaning                                                                                                      |
| ---------- | ------------------------------------------------------------------------------------------------------------ |
| `TARGETS`  | requests in flight per pod, against the target of 20. `m` means thousandths: `14792m` is 14.8                 |
| `REPLICAS` | pods the autoscaler last saw. It trails the second terminal by up to about 15 seconds                         |

In the second terminal, `READY` is `ready/wanted`: `2/3` means a third pod is starting, `7/5` that two are about to go.

When to expect what, counted from the start of the load:

| Time          | Pods   | Why                                                          |
| ------------- | ------ | ------------------------------------------------------------ |
| 0             | 2      |                                                              |
| about 1 min   | 3      | the number is an average over the last minute, so it rises slowly |
| about 1.5 min | 7      |                                                              |
| 4.5 min       | 7      | k6 ends                                                      |
| about 6.5 min | 5      | the autoscaler waits 2 minutes before removing pods          |
| about 7.5 min | 3      | then removes at most 2 a minute                              |
| about 8.5 min | 2      | the minimum                                                  |

7 pods, not 8: 150 in flight over 7 pods is 21.4 each, and the autoscaler ignores a difference of less than 10% from the target. A run can also end at 8.

When k6 ends it prints a summary. The line that matters:

```
http_req_failed................: 0.00%  0 out of 12208
```

### 4. What to read afterwards

The autoscaler records every change it made. Kubernetes keeps these events for about an hour. Wait until `REPLICAS` is back at `2`, then:

```sh
kubectl -n chat describe hpa keda-hpa-backend
```

At the end, under `Events`, you find the way up and the way down (shortened here):

```
Reason             Age    Message
SuccessfulRescale  8m12s  New size: 3; reason: external metric ... above target
SuccessfulRescale  7m57s  New size: 5; reason: external metric ... above target
SuccessfulRescale  7m42s  New size: 7; reason: external metric ... above target
SuccessfulRescale  2m41s  New size: 5; reason: All metrics below target
SuccessfulRescale  101s   New size: 3; reason: All metrics below target
SuccessfulRescale  41s    New size: 2; reason: All metrics below target
```

If you ran the load more than once within the hour, an event that repeats is listed once, as `(x3 over 46m)`: it happened 3 times, and the first age is the latest. The list is then not in order, and older sizes appear too. Use `Age` to pick out your run.

### It passed if

- the pods went above 2 under load,
- they returned to 2 afterwards,
- `http_req_failed` is below 1%.

### If it does not

| You see                              | Look at                                                                                  |
| ------------------------------------ | ---------------------------------------------------------------------------------------- |
| `TARGETS` is `<unknown>`             | `kubectl -n chat describe scaledobject backend`: KEDA cannot read the number              |
| `TARGETS` stays at `0` under load    | the query in Prometheus, below: it may match nothing                                      |
| the pods do not go back to 2         | something else still sends requests: `TARGETS` is above `0`                               |

To open Prometheus at `http://localhost:9090`:

```sh
kubectl -n observability port-forward svc/prometheus 9090
```

and run the query the autoscaler uses:

```promql
sum(rate(traefik_service_request_duration_seconds_sum{service=~"chat-app-by-method-.*"}[1m]))
```

## Failure drills

Each drill breaks one thing while k6 sends messages, and reports the failed requests and the time to recover.

```sh
task test:drills
```

It takes about 20 minutes and needs what the section above needs. To run some of them only:

```sh
infra/scripts/test-drills.sh pod drain primary slow failing
```

The load is 30 users who each send one message at a time, at most 15 a second together. The drills break the local cluster on purpose and repair it afterwards: the drain replaces backend pods first, until the node it drains has one, and the two model drills roll the backend twice with Terraform.

### Results

One run of each, on one machine.

| Drill     | What breaks                                                              | Requests | Failed                                 | Recovery                                                  |
| --------- | ------------------------------------------------------------------------ | -------- | -------------------------------------- | --------------------------------------------------------- |
| `pod`     | a backend pod is deleted                                                 | 1514     | 0                                      | healthy after 10s                                         |
| `drain`   | the node with the MongoDB primary and a backend pod is drained for 30s+  | 1840     | 0                                      | healthy after 67s                                         |
| `primary` | the MongoDB primary is killed (`SIGKILL`)                                | 1451     | 47 (3.2%): `503`                       | new primary after 15s, last failure 10s, healthy after 19s |
| `slow`    | the model takes up to 30s, for 60s                                       | 2566     | 666 (26.0%): 538 `503`, 128 `504`      | last failure 31s, healthy after 36s                       |
| `failing` | the model fails half of the time, for 60s                                | 3106     | 1176 (37.9%): 90 `502`, 1086 `503`     | last failure 27s, healthy after 37s                       |

Times count from the fault. For `slow` and `failing` they count from the start of the repair, so they include rolling the backend. `healthy` means every pod is ready again and MongoDB has a primary. The percentage is of the whole run, not only of the time the fault lasted.

| Status | Meaning here                                                              |
| ------ | ------------------------------------------------------------------------- |
| `502`  | the model failed                                                          |
| `503`  | the database could not be used, or the circuit breaker rejected the request |
| `504`  | the model did not answer within 10s                                       |

### Reading them

- Planned removals (`pod`, `drain`) lose nothing: the backend finishes its requests before it stops, and a MongoDB primary that is asked to stop hands over first.
- A killed primary cannot hand over, so the other members first have to notice. Messages fail until one of them is elected. Deleting the pod, even with `--force`, is not the same: it still gives MongoDB a moment to hand over.
- With a failing model, most failures are `503` from the circuit breaker. Once it opens it rejects every message, also those that would have succeeded. It protects the service at the price of more failed requests.

Not covered: the load only sends `POST /api/v1/chats`, so the retry of `GET` requests is not exercised.
