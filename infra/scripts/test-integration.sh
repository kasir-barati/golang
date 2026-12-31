#!/bin/sh
# Runs tests/ against the built image and a throwaway MongoDB.
set -eu

. "$(dirname "$0")/common.sh"

name="chat-test-$$"
image="chat-service:test"

cleanup() {
  status=$?
  if [ "$status" -ne 0 ]; then
    for container in "$name-api" "$name-failing"; do
      echo "--- logs of $container" >&2
      docker logs --tail 20 "$container" >&2 || true
    done
  fi
  docker rm -f "$name-api" "$name-failing" "$name-mongodb" > /dev/null 2>&1 || true
  docker network rm "$name" > /dev/null 2>&1 || true
}
trap cleanup EXIT
trap 'exit 130' INT TERM

# start_service NAME FAILURE_RATE
start_service() {
  docker run -d --name "$1" --network "$name" -p 127.0.0.1::8080 \
    -e MONGODB_URI=mongodb://mongodb:27017 \
    -e LLM_MAX_LATENCY=500ms \
    -e LLM_FAILURE_RATE="$2" \
    "$image" > /dev/null
}

docker build -q --provenance=false -t "$image" "$repo_root" > /dev/null
docker network create "$name" > /dev/null
docker run -d --name "$name-mongodb" --network "$name" --network-alias mongodb \
  -p 127.0.0.1::27017 mongo:8.0 > /dev/null
start_service "$name-api" 0
start_service "$name-failing" 1

MONGODB_TEST_URI="mongodb://$(docker port "$name-mongodb" 27017/tcp)"
CHAT_TEST_URL="http://$(docker port "$name-api" 8080/tcp)"
CHAT_TEST_FAILING_URL="http://$(docker port "$name-failing" 8080/tcp)"
export MONGODB_TEST_URI CHAT_TEST_URL CHAT_TEST_FAILING_URL

cd "$repo_root"
# -count=1 because Go cannot see that the image changed.
go tool -modfile=tools/go.mod gotestsum --format testdox -- -count=1 -tags=integration ./tests/...
