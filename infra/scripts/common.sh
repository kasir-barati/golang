# Sourced by start-dev.sh and stop-dev.sh, which live in the same directory.
repo_root="$(cd "$(dirname "$0")/../.." && pwd)"
cluster_dir="$repo_root/infra/terraform/local/1-cluster"
app_dir="$repo_root/infra/terraform/local/2-app"
cluster_name="chat"

remove_state() {
  rm -f "${cluster_dir:?}"/terraform.tfstate* "${cluster_dir:?}/${cluster_name:?}-config" "${app_dir:?}"/terraform.tfstate*
}
