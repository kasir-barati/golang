# Resilient Chat Service

A chat API in Go in front of a slow, unreliable language model (a fake one), with the chats persisted in MongoDB, on a Kubernetes cluster.

- `POST /api/v1/chats` takes `{chatId?, message}` and returns the reply. Without `chatId` it starts a chat.
- `GET /api/v1/chats` lists chats, newest first, with cursor pagination.

## Architecture

```text
          ┌────────┐
          │ Client │
          └────────┘
              |
              | localhost:8080
              v
         ┌─────────┐                ┌────────────┐
         │ Traefik │ --- metrics -> │ Prometheus │ <─┐
         │ 1 pod   │                └────────────┘   |
         └─────────┘                              metrics
              │                                      |
         rate limit,                              ┌──────┐
       in-flight limit,                           | KEDA |
       circuit breaker,                           └──────┘
        retry of GET,                                |
     30s cap, round robin.                           |
              |                                sets the number
              v                                of backend pods
 ┌─────────────────────────────┐                     |
 | Backend                     |                     |
 | 2 to 10 pods                | <───────────────────┘
 | fake model, inside each pod |
 └─────────────────────────────┘
              |
              v
  ┌──────────────────────────┐
  | MongoDB replica set      |
  | 1 primary, 2 secondaries |
  | one per node             |
  └──────────────────────────┘
```

The cluster is [kind](https://kind.sigs.k8s.io) with one control-plane node, which runs Traefik, and three workers. Terraform deploys everything. Chats are one document each, with their messages inside: [the database decision](chat-database-decision.md).

A message is sent to the model first. The message and the reply are then written in one operation, so a failed call leaves no half chat.

## Run it

```sh
task init        # once: dependencies, git hooks and a .env file (needs Go and NodeJS)
task dev:start   # build the image, create the cluster, deploy
task dev:stop    # delete the cluster and everything in it
```

Swagger UI is at `http://localhost:8080/docs`.

> [!TIP]
>
> - `task --list` shows only desc.
> - `task --summary test:rollout` prints the summary, then the commands, without running the task. If a task has no summary, it prints desc.

### Load Lest Results

One run of `tests/load/chat.js` on one machine: up to 150 users, each sending message after message, for 4.5 minutes.

| Measure                      | Result                       |
| ---------------------------- | ---------------------------- |
| Requests                     | 12,208, about 45 a second    |
| Failed                       | 0                            |
| Response time                | median 2.8s, 95% within 4.8s |
| Pods                         | 2 to 7, held, then back to 2 |
| Back at 2 after the load end | about 4 minutes              |

The response time is the fake model's: between 0.5s and 5s.

### Settings

- The backend is configured thorough environment variables which are read at startup.
- For the local cluster, set them in `.env` with a `TF_VAR_` prefix, then run `task dev:start`:
  ```sh
  TF_VAR_SOME_ENV=some.value
  ```
- `.env.example` has them all with their defaults.

  These variables are set by Terraform

  | Variable      | Default | Meaning        |
  | ------------- | :-----: | -------------- |
  | `MONGODB_URI` |  none   | URL of MongoDB |

## How Failures are Handled

What each status of the API means is in Swagger UI (`/docs`), written next to the handlers in `internal/chat/handler.go`. This table covers how the system behaves around them.

| What goes wrong                     | What happens                                                                     | The caller gets                       | Checked by                        |
| ----------------------------------- | -------------------------------------------------------------------------------- | ------------------------------------- | --------------------------------- |
| Many requests fail                  | Traefik's circuit breaker opens                                                  | `503`                                 | drills `slow`, `failing`          |
| The database is slow or away        | the call is given up after 3s; pods that cannot reach a primary stop being ready | `503`                                 | integration test, drill `primary` |
| The MongoDB primary dies            | the other members elect a new one                                                | `503` until then                      | drill `primary`                   |
| A node is drained                   | members and pods are spread over nodes, so enough of them stay up                | nothing                               | drill `drain`                     |
| A backend pod is stopped or updated | it serves 5s more, then finishes its requests; updates start the new pod first   | nothing                               | `test:rollout`, drill `pod`       |
| A backend pod stops answering       | Kubernetes restarts it; Traefik retries a `GET` that got no answer               | an error for a `POST` it had received | not tested                        |
| A handler panics                    | the service logs it and keeps running                                            | `500`                                 | unit test                         |
| One client sends too much           | above 200 requests a second (bursts of 400) Traefik refuses                      | `429`                                 | `test:policies`                   |
| Too much is in flight               | Traefik refuses above 200, a pod above 100                                       | `429`, `503` with `Retry-After`       | `test:policies`, integration test |
| A request takes over 30s            | Traefik gives up, which cancels it in the service                                | `504`                                 | not tested by a script            |

Only `GET` is retried: repeating a `POST` could store a message twice. A reply is sent only after a majority of the MongoDB members has the chat (the MongoDB default), so it survives losing the primary.

The circuit breaker opens when over 30% of requests end in `502` or `504`, or over 30% of answers are `500`. It then refuses everything for 10s and lets requests back gradually over the next 10s. `GET` and `POST` have their own, so failing messages do not block listing chats.

More: [deadlines](deadlines.md), [graceful shutdown](graceful-shutdown.md), [rate limiting](rate-limiting.md).

## How it scales

The backend keeps no state, so it scales by adding pods. It waits for the model most of the time and uses little CPU, so it scales on the number of requests in flight.

- Target: 20 requests in flight per pod. 2 pods at least, 10 at most.
- The number comes from Traefik through Prometheus, averaged over the last minute, so it lags by about half a minute.
- Pods are removed only after 2 minutes of lower load, at most 2 a minute.
- 10 pods at 20 each is 200, the most Traefik lets through at once.

MongoDB does not scale this way: every read and write goes to the one primary, and the secondaries are standbys.

Why it is built like this: [scaling on requests in flight](autoscaling-metrics.md).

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

| Column     | Meaning                                                                                       |
| ---------- | --------------------------------------------------------------------------------------------- |
| `TARGETS`  | requests in flight per pod, against the target of 20. `m` means thousandths: `14792m` is 14.8 |
| `REPLICAS` | pods the autoscaler last saw. It trails the second terminal by up to about 15 seconds         |

In the second terminal, `READY` is `ready/wanted`: `2/3` means a third pod is starting, `7/5` that two are about to go.

When to expect what, counted from the start of the load:

| Time          | Pods | Why                                                               |
| ------------- | ---- | ----------------------------------------------------------------- |
| 0             | 2    |                                                                   |
| about 1 min   | 3    | the number is an average over the last minute, so it rises slowly |
| about 1.5 min | 7    |                                                                   |
| 4.5 min       | 7    | k6 ends                                                           |
| about 6.5 min | 5    | the autoscaler waits 2 minutes before removing pods               |
| about 7.5 min | 3    | then removes at most 2 a minute                                   |
| about 8.5 min | 2    | the minimum                                                       |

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

| You see                           | Look at                                                                      |
| --------------------------------- | ---------------------------------------------------------------------------- |
| `TARGETS` is `<unknown>`          | `kubectl -n chat describe scaledobject backend`: KEDA cannot read the number |
| `TARGETS` stays at `0` under load | the query in Prometheus, below: it may match nothing                         |
| the pods do not go back to 2      | something else still sends requests: `TARGETS` is above `0`                  |

To open Prometheus at `http://localhost:9090`:

```sh
kubectl -n observability port-forward svc/prometheus 9090
```

and run the query the autoscaler uses:

```promql
sum(rate(traefik_service_request_duration_seconds_sum{service=~"chat-app-by-method-.*"}[1m]))
```

### Results

One run of each, on one machine.

| Drill     | What breaks                                                             | Requests | Failed                             | Recovery                                                   |
| --------- | ----------------------------------------------------------------------- | -------- | ---------------------------------- | ---------------------------------------------------------- |
| `pod`     | a backend pod is deleted                                                | 1514     | 0                                  | healthy after 10s                                          |
| `drain`   | the node with the MongoDB primary and a backend pod is drained for 30s+ | 1840     | 0                                  | healthy after 67s                                          |
| `primary` | the MongoDB primary is killed (`SIGKILL`)                               | 1451     | 47 (3.2%): `503`                   | new primary after 15s, last failure 10s, healthy after 19s |
| `slow`    | the model takes up to 30s, for 60s                                      | 2566     | 666 (26.0%): 538 `503`, 128 `504`  | last failure 31s, healthy after 36s                        |
| `failing` | the model fails half of the time, for 60s                               | 3106     | 1176 (37.9%): 90 `502`, 1086 `503` | last failure 27s, healthy after 37s                        |

Times count from the fault. For `slow` and `failing` they count from the start of the repair, so they include rolling the backend. `healthy` means every pod is ready again and MongoDB has a primary. The percentage is of the whole run, not only of the time the fault lasted.

| Status | Meaning here                                                                     |
| ------ | -------------------------------------------------------------------------------- |
| `502`  | the model failed                                                                 |
| `503`  | the database could not be used, no pod was ready, or the circuit breaker refused |
| `504`  | the model did not answer within 10s                                              |

### Reading them

- Planned removals (`pod`, `drain`) lose nothing: the backend finishes its requests before it stops, and a MongoDB primary that is asked to stop hands over first.
- A killed primary cannot hand over, so the other members first have to notice. Messages fail until one of them is elected. Deleting the pod, even with `--force`, is not the same: it still gives MongoDB a moment to hand over.
- With a failing model, most failures are `503` from the circuit breaker. Once it opens it rejects every message, also those that would have succeeded. It protects the service at the price of more failed requests.

Not covered: the load only sends `POST /api/v1/chats`, so the retry of `GET` requests is not exercised.

## Limits

- One region, one cluster.
- One MongoDB primary takes all reads and writes. More members do not add capacity, and with two of the three gone there is no primary.
- A chat is at most 16 MB, a message at most 10,000 characters.
- One Traefik pod locally: without it the service is unreachable.
- One client can take all 200 in-flight slots.
- No authentication: every caller sees every chat.
- The passwords in Terraform are for the throwaway local cluster.
- There is no cloud deployment yet. A cloud cluster has to provide Traefik, Prometheus and KEDA.

Not tested: a node that crashes (the drain is a planned one), the loss of two MongoDB members, Traefik or Prometheus failing, and 9 or 10 pods. KEDA 2.21 is tested by its authors up to Kubernetes 1.36; this cluster runs 1.37.
