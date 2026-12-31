#!/bin/sh
# Runs tests/ against the built image and a throwaway MongoDB.
set -eu

. "$(dirname "$0")/common.sh"

name="chat-test-$$"
image="chat-service:test"
containers="$name-api $name-failing $name-slow $name-busy $name-nodb $name-draining"

cleanup() {
  status=$?
  if [ "$status" -ne 0 ]; then
    for container in $containers; do
      echo "--- logs of $container" >&2
      docker logs --tail 20 "$container" >&2 || true
    done
  fi
  docker rm -f $containers "$name-mongodb" > /dev/null 2>&1 || true
  docker network rm "$name" > /dev/null 2>&1 || true
}
trap cleanup EXIT
trap 'exit 130' INT TERM

# start_service NAME [docker run options...]
start_service() {
  service="$1"
  shift
  docker run -d --name "$service" --network "$name" -p 127.0.0.1::8080 \
    -e MONGODB_URI=mongodb://mongodb:27017 \
    -e LLM_MAX_LATENCY=500ms \
    "$@" "$image" > /dev/null
}

url() {
  echo "http://$(docker port "$1" 8080/tcp)"
}

docker build -q --provenance=false -t "$image" "$repo_root" > /dev/null
docker network create "$name" > /dev/null
docker run -d --name "$name-mongodb" --network "$name" --network-alias mongodb \
  -p 127.0.0.1::27017 mongo:8.0 > /dev/null
start_service "$name-api"
start_service "$name-failing" -e LLM_FAILURE_RATE=1
start_service "$name-slow" -e LLM_TIMEOUT=100ms
start_service "$name-busy" -e MAX_IN_FLIGHT=1
start_service "$name-nodb" -e MONGODB_URI=mongodb://nowhere:27017 -e DB_TIMEOUT=500ms
start_service "$name-draining"

MONGODB_TEST_URI="mongodb://$(docker port "$name-mongodb" 27017/tcp)"
CHAT_TEST_URL="$(url "$name-api")"
CHAT_TEST_FAILING_URL="$(url "$name-failing")"
CHAT_TEST_SLOW_URL="$(url "$name-slow")"
CHAT_TEST_BUSY_URL="$(url "$name-busy")"
CHAT_TEST_NODB_URL="$(url "$name-nodb")"
CHAT_TEST_DRAINING_URL="$(url "$name-draining")"
CHAT_TEST_DRAINING_CONTAINER="$name-draining"
export MONGODB_TEST_URI CHAT_TEST_URL CHAT_TEST_FAILING_URL CHAT_TEST_SLOW_URL \
  CHAT_TEST_BUSY_URL CHAT_TEST_NODB_URL CHAT_TEST_DRAINING_URL CHAT_TEST_DRAINING_CONTAINER

cd "$repo_root"
# -count=1 because Go cannot see that the image changed.
go tool -modfile=tools/go.mod gotestsum --format testdox -- -count=1 -tags=integration ./tests/...
