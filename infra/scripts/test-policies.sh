#!/bin/sh
# Checks Traefik's balancing and limits against the running local cluster.
set -eu

. "$(dirname "$0")/common.sh"

export KUBECONFIG="$cluster_dir/$cluster_name-config"
url="http://localhost:8080/api/v1/chats"
failed=0

check() {
  if [ "$2" -gt 0 ]; then
    echo "ok: $1"
  else
    echo "FAIL: $1"
    failed=1
  fi
}

# Sends the requests of the URL range all at once and prints their status codes.
flood() {
  curl -s -Z --parallel-immediate --parallel-max 300 -m 60 -o /dev/null -w '%{stderr}%{http_code}\n' "$@" 2>&1 > /dev/null
}

since="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
for _ in $(seq 20); do
  curl -s -o /dev/null "$url?limit=1"
done
pods=0
for pod in $(kubectl -n chat get pods -l app=backend -o name); do
  served="$(kubectl -n chat logs "$pod" --since-time="$since" | grep -c 'path=/api/v1/chats' || true)"
  echo "$pod served $served requests"
  [ "$served" -eq 0 ] || pods=$((pods + 1))
done
check "requests reach several pods" $((pods - 1))

sleep 3
limited="$(flood "$url?limit=1&n=[1-3000]" | grep -c 429 || true)"
check "rate limit answers 429 ($limited of 3000)" "$limited"

# Fewer requests than the burst of the rate limit, so a 429 here is the in-flight limit.
# Each also has its own Host and X-Limit-In-Flight, neither of which may give it its own count.
codes="$(for i in $(seq 300); do
  [ "$i" -eq 1 ] || echo next
  cat << REQUEST
url = "$url"
header = "Host: client$i"
header = "X-Limit-In-Flight: client$i"
header = "Content-Type: application/json"
data = "{\"message\":\"hello\"}"
output = "/dev/null"
write-out = "%{stderr}%{http_code}\n"
max-time = 60
REQUEST
done | curl -s -Z --parallel-immediate --parallel-max 300 -K - 2>&1 > /dev/null)"
limited="$(echo "$codes" | grep -c 429 || true)"
check "in-flight limit answers 429 whatever the headers ($limited of 300)" "$limited"

exit "$failed"
