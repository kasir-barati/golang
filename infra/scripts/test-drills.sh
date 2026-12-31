#!/bin/sh
# Breaks parts of the running local cluster under load and reports what requests saw.
# Usage: test-drills.sh [pod|drain|primary|slow|failing]...   (all of them by default)
set -eu

. "$(dirname "$0")/common.sh"

export KUBECONFIG="$cluster_dir/$cluster_name-config"
name="chat-drill-$$"
drained=""
broken=""
image="$(kubectl -n chat get deploy backend -o jsonpath='{.spec.template.spec.containers[0].image}')"

kube() {
  kubectl -n chat "$@"
}

# set_environment '{NAME="value"}' rolls the pods with these extra variables.
set_environment() {
  terraform -chdir="$app_dir" apply -auto-approve -var "image=$image" \
    -var "mongodb_image=$mongodb_image" -var "environment=$1" > /dev/null
  kube rollout status deploy/backend --timeout=5m > /dev/null
}

cleanup() {
  docker rm -f "$name" > /dev/null 2>&1 || true
  [ -z "$drained" ] || kubectl uncordon "$drained" || true
  [ -z "$broken" ] || set_environment '{}' || true
}
trap cleanup EXIT
trap 'exit 130' INT TERM

now() {
  date +%s%3N
}

seconds_since() {
  echo $((($2 - $1 + 500) / 1000))
}

# "member election-id" of the primary that takes writes, or nothing.
leader() {
  for member in 0 1 2; do
    answer="$(kube exec "mongodb-$member" -c mongodb --request-timeout=5s -- mongosh --quiet --eval \
      'const h = db.hello(); h.isWritablePrimary ? h.me.split(".")[0] + " " + h.electionId : ""' 2> /dev/null)" || continue
    [ -z "$answer" ] || {
      echo "$answer"
      return
    }
  done
}

primary() {
  leader | cut -d' ' -f1
}

healthy() {
  [ "$(kube get deploy backend -o jsonpath='{.status.readyReplicas}')" = "$(kube get deploy backend -o jsonpath='{.spec.replicas}')" ] &&
    [ "$(kube get statefulset mongodb -o jsonpath='{.status.readyReplicas}')" = 3 ] &&
    ! kube get pods --no-headers | grep -q Terminating &&
    [ -n "$(primary)" ]
}

wait_healthy() {
  for _ in $(seq 150); do
    ! healthy || return 0
    sleep 2
  done
  echo "the cluster did not recover" >&2
  return 1
}

backends_on() {
  kube get pods -l app=backend --field-selector "spec.nodeName=$1" -o name | wc -l
}

# The drain should take a backend pod along with the primary. The scheduler chooses, so try a few times.
prepare_drain() {
  node="$(kube get pod "$(primary)" -o jsonpath='{.spec.nodeName}')"
  for _ in $(seq 6); do
    [ "$(backends_on "$node")" = 0 ] || return 0
    kube delete "$(kube get pods -l app=backend -o name | head -1)" > /dev/null
    wait_healthy
  done
}

# Each fault sets "mark", the moment recovery is counted from.
fault_pod() {
  pod="$(kube get pods -l app=backend -o name | head -1)"
  mark="$(now)"
  kube delete "$pod" > /dev/null
  note="deleted ${pod#pod/}"
}

fault_drain() {
  member="$(primary)"
  drained="$(kube get pod "$member" -o jsonpath='{.spec.nodeName}')"
  apps="$(backends_on "$drained")"
  mark="$(now)"
  kubectl drain "$drained" --ignore-daemonsets --delete-emptydir-data --timeout=120s > /dev/null
  sleep 30
  kubectl uncordon "$drained" > /dev/null
  note="drained $drained, which ran the primary $member and $apps backend pod(s)"
  drained=""
}

fault_primary() {
  before="$(leader)"
  member="${before%% *}"
  node="$(kube get pod "$member" -o jsonpath='{.spec.nodeName}')"
  mark="$(now)"
  # SIGKILL from the node, so mongod cannot hand over. Deleting the pod, even by force, lets it try.
  docker exec "$node" pkill -KILL -x mongod
  after=""
  for _ in $(seq 60); do
    after="$(leader)"
    [ -z "$after" ] || [ "$after" = "$before" ] || break
    sleep 1
  done
  note="killed $member; ${after%% *} was elected after $(seconds_since "$mark" "$(now)")s"
}

# fault_model VARIABLES: breaks the model for 60s. Recovery counts from the start of the repair.
fault_model() {
  broken=1
  set_environment "$1"
  sleep 60
  mark="$(now)"
  set_environment '{}'
  broken=""
  note="$1 for 60s, then removed"
}

fault_slow() {
  fault_model '{LLM_MAX_LATENCY="30s"}'
}

fault_failing() {
  fault_model '{LLM_FAILURE_RATE="0.5"}'
}

# drill NAME SECONDS_OF_LOAD
drill() {
  wait_healthy
  [ "$1" != drain ] || prepare_drain
  # Long enough for a circuit breaker that the last drill opened to close again.
  sleep 30

  # At most 15 requests a second: without the minimum, fast failures turn the load into a flood.
  docker create --name "$name" --network host -e BASE_URL=http://localhost:8080 \
    grafana/k6:2.4.0 run --quiet --vus 30 --duration "$2s" --min-iteration-duration 2s /load.js > /dev/null
  docker cp "$repo_root/tests/load/chat.js" "$name:/load.js"
  docker start "$name" > /dev/null
  sleep 30

  "fault_$1"
  wait_healthy
  healthy_at="$(now)"

  [ "$(docker inspect --format '{{.State.Running}}' "$name")" = true ] || note="$note (the load ended first)"
  docker wait "$name" > /dev/null
  log="$(docker logs "$name" 2>&1)"
  docker rm "$name" > /dev/null

  total="$(echo "$log" | sed -n 's/^ *http_reqs\.*: *\([0-9]*\).*/\1/p')"
  failures="$(echo "$log" | grep -o 'failed [0-9]* [0-9]*' || true)"
  failed=0
  recovered=0
  codes="none"
  if [ -n "$failures" ]; then
    failed="$(echo "$failures" | wc -l)"
    last="$(echo "$failures" | awk '{print $2}' | sort -n | tail -1)"
    recovered="$(seconds_since "$mark" "$last")"
    [ "$recovered" -gt 0 ] || recovered=0
    codes="$(echo "$failures" | awk '{print $3}' | sort | uniq -c | awk '{printf "%s%s x %s", sep, $1, $2; sep = ", "}')"
  fi

  echo "== $1: $note"
  echo "   requests $total, failed $failed ($(awk "BEGIN {printf \"%.1f\", 100 * $failed / $total}")%): $codes"
  echo "   last failure ${recovered}s after the mark, healthy again after $(seconds_since "$mark" "$healthy_at")s"
}

[ "$#" -gt 0 ] || set -- pod drain primary slow failing
for scenario in "$@"; do
  case "$scenario" in
    pod | primary) drill "$scenario" 150 ;;
    drain) drill "$scenario" 180 ;;
    slow | failing) drill "$scenario" 270 ;;
    *)
      echo "unknown drill: $scenario" >&2
      exit 2
      ;;
  esac
done
