#!/bin/sh
set -eu

. "$(dirname "$0")/common.sh"

# Both roots need it: one loads it into the cluster, the other deploys it.
mongodb_image="mongo:8.0"

for tool in docker terraform kind kubectl; do
  command -v "$tool" > /dev/null || {
    echo "Error: $tool is not installed." >&2
    exit 1
  }
done

# Terraform cannot refresh a cluster that no longer exists, so a leftover state is forgotten.
if ! kind get clusters 2> /dev/null | grep -qx "$cluster_name"; then
  remove_state
fi

# Tagging by image ID makes Terraform load and roll out a rebuilt image.
# Provenance attestations are timestamped and would change the ID on every build.
docker build --provenance=false -t chat-service:dev "$repo_root"
image_id="$(docker image inspect --format '{{.Id}}' chat-service:dev)"
image="chat-service:$(echo "${image_id#sha256:}" | cut -c1-12)"
docker tag chat-service:dev "$image"

terraform -chdir="$cluster_dir" init
terraform -chdir="$cluster_dir" apply -auto-approve -var "image=$image" -var "mongodb_image=$mongodb_image"
terraform -chdir="$app_dir" init
terraform -chdir="$app_dir" apply -auto-approve -var "image=$image" -var "mongodb_image=$mongodb_image"

cat <<EOT

Swagger UI: http://localhost:8080/docs

  export KUBECONFIG=$cluster_dir/$cluster_name-config
  kubectl -n chat get pods -o wide
EOT
