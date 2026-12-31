# Kubernetes Jobs

A Job runs a pod until its task succeeds, and then stops. It is the standard Kubernetes way to run something that has an end.

| Resource     | Use it for                   | When the program exits                     |
| ------------ | ---------------------------- | ------------------------------------------ |
| `Deployment` | a server that keeps running  | it is started again                        |
| `Job`        | a task that runs to the end  | it is retried if it failed, otherwise done |
| `CronJob`    | a task that runs on schedule | the same, with a new `Job` for every run   |

## What people use Jobs for

- Database migrations before a new version is deployed.
- One-time setup: creating database users, buckets or queues, or starting a database cluster.
- Loading seed or test data.
- Batch work and backups, the latter usually as a `CronJob`.

Keeping such tasks out of the application has two benefits. They do not run again in every replica at every start, and the application does not need the administrator password they often require.

## Writing a safe Job

- **Make it safe to run twice.** A failed Job is retried, and Kubernetes can occasionally start the same task more than once. Check before you create: "add the user if it is missing".
- **Exit with a non-zero code on failure.** That is how Kubernetes knows to retry.
- **Limit the retries.** `backoffLimit` is the number of retries before the Job counts as failed (6 by default). `activeDeadlineSeconds` limits the total time.
- **Choose a restart policy.** A Job allows `Never`, which starts a new pod for every retry and keeps the failed ones for their logs, or `OnFailure`, which restarts the container in the same pod.
- **Keep passwords in a `Secret`,** not in the pod's environment definition or command.

## Example with Terraform

A database migration. It assumes an existing `kubernetes` provider and a namespace `shop`. The image and command stand for your own.

```hcl
variable "database_url" {
  type      = string
  sensitive = true
}

resource "kubernetes_secret_v1" "migrate" {
  metadata {
    name      = "migrate"
    namespace = "shop"
  }

  data = {
    DATABASE_URL = var.database_url
  }
}

resource "kubernetes_job_v1" "migrate" {
  metadata {
    name      = "migrate"
    namespace = "shop"
  }

  spec {
    backoff_limit = 4

    template {
      metadata {}

      spec {
        restart_policy = "Never"

        container {
          name    = "migrate"
          image   = "registry.example.com/shop/api:1.4.0"
          command = ["/app/migrate"]

          env_from {
            secret_ref {
              name = kubernetes_secret_v1.migrate.metadata[0].name
            }
          }
        }
      }
    }
  }

  # Terraform waits, and the apply fails if the Job does.
  wait_for_completion = true

  timeouts {
    create = "5m"
    update = "5m"
  }
}
```

To make a `Deployment` in the same configuration wait for the migration, add this inside its resource:

```hcl
depends_on = [kubernetes_job_v1.migrate]
```

## Running it again

A finished Job does not run again by itself, and Kubernetes does not let you change its pod template. When you change the template, for example the image tag, Terraform deletes the Job and creates a new one, which runs the task again. Changing only the contents of the `Secret` does not.

Be careful with `ttlSecondsAfterFinished`, which deletes finished Jobs. With Terraform, the next apply sees the Job missing and creates it again, so the task reruns.

To see what happened:

```sh
kubectl -n shop get jobs
kubectl -n shop logs job/migrate
```

## Alternatives

- **Init container:** runs before the application in every pod. Good for waiting on a dependency or preparing files, not for work that should happen once.
- **Pipeline step:** CI/CD runs the task itself. It needs network access to whatever the task touches.
- **Deployment tool hooks:** Helm and Argo CD can run a Job before or after a release.

## Examples in real projects

- The chat service in this repository uses a Job to start a MongoDB replica set and create the application's database user (`infra/terraform/modules/job`).
- [`smart-novel` has a similar `job` module and runs it for the tasks its app must complete before being deployed](https://github.com/Ponos-OS/smart-novel/blob/3c2412d746b459d42103d616ceaac771d4eed665/infra/terraform/hetzner/main.tf#L80-L87).

## References

- [Kubernetes Jobs](https://kubernetes.io/docs/concepts/workloads/controllers/job/)
- [CronJob](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/)
- [`kubernetes_job_v1`](https://registry.terraform.io/providers/hashicorp/kubernetes/latest/docs/resources/job_v1)
