mock_provider "kubernetes" {}

variables {
  namespace = "chat"
  name      = "mongodb-init"
  image     = "mongo:8.0"
  command   = ["mongosh", "--version"]
}

run "keeps_secrets_out_of_the_pod_spec" {
  command = plan

  variables {
    environment        = { MONGODB_USER = "chat" }
    secret_environment = { MONGODB_PASSWORD = "password" }
  }

  assert {
    condition     = length(kubernetes_job_v1.job.spec[0].template[0].spec[0].container[0].env) == 1 && toset(keys(nonsensitive(kubernetes_secret_v1.job.data))) == toset(["MONGODB_PASSWORD"])
    error_message = "the password must be in the Secret"
  }
}
