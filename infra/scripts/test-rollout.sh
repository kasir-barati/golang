#!/bin/sh
# Restarts every backend pod of the local cluster under load and fails if any
# request does. Needs "task dev:start".
set -eu

. "$(dirname "$0")/common.sh"

export KUBECONFIG="$cluster_dir/$cluster_name-config"
url="http://localhost:8080/api/v1/chats"
clients=10
work="$(mktemp -d)"

load() {
  while [ ! -e "$work/stop" ]; do
    curl -s -o /dev/null -w '%{http_code}\n' --max-time 30 \
      -H 'Content-Type: application/json' -d '{"message":"rollout"}' "$url" || true
  done
}

trap 'touch "$work/stop"; wait; rm -rf "${work:?}"' EXIT
trap 'exit 130' INT TERM

i=0
while [ "$i" -lt "$clients" ]; do
  load >> "$work/codes-$i" &
  i=$((i + 1))
done

sleep 5
kubectl -n chat rollout restart deployment/backend
kubectl -n chat rollout status deployment/backend --timeout=3m
sleep 10
touch "$work/stop"
wait

total="$(cat "$work"/codes-* | wc -l)"
failed="$(cat "$work"/codes-* | grep -cv '^200$' || true)"
echo "requests: $total, failed: $failed"
cat "$work"/codes-* | sort | uniq -c
[ "$total" -gt 0 ] && [ "$failed" -eq 0 ]
