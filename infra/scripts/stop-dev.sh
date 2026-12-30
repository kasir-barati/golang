#!/bin/sh
set -eu

. "$(dirname "$0")/common.sh"

# The environment is throwaway and everything in it lives in the cluster.
kind delete cluster --name "$cluster_name"
remove_state
