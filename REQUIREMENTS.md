# Resilient, Scalable Chat Service in Go

## Working rules

- Follow `docs/process/PROCESS.md`: one step per pass, then stop and wait for my code review.

## Scope and decisions (please check these)

- Branch `feat/resilient-chat-service`, code at the repository root, in the root Go module.
- Based on `/home/mjb/projects/Ponos-OS/golang-template`: Huma, chi, Fx, slog, config validation, lint and tests. Postgres is replaced by MongoDB.
- MongoDB is accessed with the official `mongo-go-driver` v2, without an ODM.
- `POST /api/v1/chats` takes `{chatId?, message}` and returns the reply; without `chatId` it starts a chat. A message has at most 10,000 characters.
- `GET /api/v1/chats` lists chats, newest first, with cursor pagination.
- The LLM is a faker behind an interface. Each call waits a random time between 0.5 s and a maximum latency. The maximum latency and the failure rate are set by environment variables. Replies are plain JSON, not streamed.
- No authentication, so every caller sees every chat.
- Local cluster: kind with 4 nodes (one control plane, three workers, one per MongoDB member). Traefik balances traffic. KEDA scales on in-flight requests from Prometheus, because CPU stays low while waiting for an LLM. The number is derived from the time Traefik spends on requests.

## Database schema

MongoDB database `chat`, one collection, `chats`. Messages are embedded in their chat. See [the decision](docs/chat-database-decision.md).

| Field                  | Type     | Description                         |
| ---------------------- | -------- | ----------------------------------- |
| `_id`                  | ObjectId | Returned by the API as `chatId`.    |
| `createdAt`            | date     | When the chat started (UTC).        |
| `messages`             | array    | Messages and replies, oldest first. |
| `messages[].role`      | string   | `user` or `assistant`.              |
| `messages[].content`   | string   | Message or reply text.              |
| `messages[].createdAt` | date     | When the message was created (UTC). |

- The LLM is called first. The message and the reply are then written in one atomic operation: `insertOne` for a new chat, `updateOne` with `$push` for an existing one.
- A chat cannot exceed MongoDB's 16 MB document limit. A message that would not fit is answered with 413.
- `GET /api/v1/chats` excludes `messages`, sorts by `_id` descending and uses the last `_id` as the cursor, so the default index is enough. Chats created by different pods within the same second may not be in exact creation order.

## Infrastructure

The design follows `/home/mjb/projects/Ponos-OS/smart-novel/infra`.

- No Compose file. Terraform deploys and configures everything on Kubernetes with the `hashicorp/kubernetes` provider.
- This service has its own modules in `infra/terraform/modules/`, used both locally and in the cloud. Nothing in smart-novel is imported or changed.
  - `app` composes `namespace`, `mongodb`, `backend`, `job`, the Traefik `IngressRoute` and middlewares and the KEDA `ScaledObject`. It knows nothing about the cluster.
  - `ingress` (Traefik), `observability` (Prometheus) and `keda` stand in for the cloud platform and are called only locally.
  - Each module has a `.tftest.hcl`.
- `local/1-cluster` creates the kind cluster, loads images and installs Traefik, Prometheus and KEDA. `local/2-app` calls `app`; it is separate because custom resources need their definitions installed first.
- `task dev:start` and `task dev:stop` run `infra/scripts/start-dev.sh` and `stop-dev.sh`.
- KEDA is installed with Terraform's Helm provider, so the Helm CLI is not needed.
- The cloud root (`hetzner/`) comes later and is not part of these steps. The cloud cluster must provide Traefik, Prometheus and KEDA; this is not checked yet.

## Steps

1. **Skeleton.** Copy the template, strip Postgres, wire Fx, add `/livez`, `/readyz` and Swagger UI at `/docs`.
   `Taskfile.yaml` provides `task test` and `task lint:check`.
   Verify: tests and lint pass, `/docs` loads in a browser.
2. **Image and cluster.** Multi-stage non-root image, `namespace`, `backend` and `ingress` modules, both local roots.
   Verify: `task dev:start` brings the cluster up, pods are Ready, `/docs` loads through Traefik.
3. **API and storage.** Faker, the two endpoints, MongoDB repository with indexes, `mongodb` module as a 3-member replica set.
   A message and its reply are saved together, so a failed call leaves no half chat.
   `task test` runs unit tests only; integration tests have their own task and use a throwaway `docker run` MongoDB.
   Verify: unit and integration tests, both calls from Swagger UI.
4. **Fault tolerance.** Deadlines for LLM and database calls, concurrency limit returning 503 with `Retry-After`,
   panic recovery, readiness that follows MongoDB, graceful shutdown that drains requests.
   In the cluster: probes, resource limits, PodDisruptionBudget, node spread and zero-downtime rolling updates.
   Verify: tests for each, using the faker's latency and failure settings; a rollout under traffic drops no requests.
5. **Traefik policies.** Load balancing, rate limit, in-flight limit, circuit breaker, retries for `GET` only
   (retrying `POST` could store a message twice). A 30s timeout on waiting for the backend's response
   (`responseHeaderTimeout`) caps every request; the service itself only limits its LLM and database calls.
   Verify: traffic reaches several pods, limits answer as configured.
6. **Autoscaling.** Prometheus, KEDA `ScaledObject` (min 2, max 10), slow scale-down to avoid flapping.
   Verify: a k6 load test (run in Docker) scales pods up, then back down after load stops.
7. **Verifying autoscaling.** In `docs/resilient-chat-service.md`, document how to run the k6 test and check for yourself,
   with `kubectl`, that the pod count went up and then down: what to watch during the run, what to read after it
   (HPA events, kept for about an hour by default), and the expected output.
   Verify: following only that section, you see the scale-up and the scale-down.
8. **Failure drills.** Under load: delete an app pod, drain a node, kill the MongoDB primary, make the faker slow or failing.
   Verify: record error rate and recovery time for each.
9. **Documentation.** Complete `docs/resilient-chat-service.md`: architecture diagram, how to run, how each failure is handled,
   how it scales, the measured results from steps 6 and 8, and the limits (one region, single MongoDB write primary,
   16 MB per chat, one Traefik replica locally, one client can take all 200 in-flight slots).

## Prerequisites

- Already installed: Go, Docker, kubectl, kind, task, Terraform.
