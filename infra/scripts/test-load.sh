#!/bin/sh
# Loads the running local cluster with k6 and watches the pods scale up, then back down.
set -eu

. "$(dirname "$0")/common.sh"

export KUBECONFIG="$cluster_dir/$cluster_name-config"
minimum=2
peak=0
name="chat-load-$$"

# Prints how many backend pods are wanted, and remembers the most seen.
watch_pods() {
  pods="$(kubectl -n chat get deploy backend -o jsonpath='{.spec.replicas}')"
  [ "$pods" -le "$peak" ] || peak="$pods"
  echo "$(date +%T) $1: $pods pods"
}

trap 'docker rm -f "$name" > /dev/null 2>&1 || true' EXIT
trap 'exit 130' INT TERM

docker create --name "$name" --network host -e BASE_URL=http://localhost:8080 \
  grafana/k6:2.4.0 run --quiet /load.js > /dev/null
docker cp "$repo_root/tests/load/chat.js" "$name:/load.js"
docker start "$name" > /dev/null

while [ "$(docker inspect --format '{{.State.Running}}' "$name")" = true ]; do
  watch_pods "under load"
  sleep 15
done

docker logs "$name" 2>&1
result="$(docker inspect --format '{{.State.ExitCode}}' "$name")"

# Removing 8 pods takes the 2 minutes of waiting plus 2 pods a minute.
for _ in $(seq 48); do
  watch_pods "load stopped"
  [ "$pods" -gt "$minimum" ] || break
  sleep 15
done

echo "peak: $peak pods, now: $pods pods, k6 exit code: $result"
[ "$result" -eq 0 ] && [ "$peak" -gt "$minimum" ] && [ "$pods" -eq "$minimum" ]
