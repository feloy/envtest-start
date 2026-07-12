#!/bin/bash
set -euo pipefail

export KUBEBUILDER_ASSETS=$(setup-envtest use -p path)

KUBECONFIG_FILE="/tmp/my-custom-kubeconfig-file"

go build -o envtest-start main.go

./envtest-start "$KUBECONFIG_FILE" &
PID=$!
export KUBECONFIG="$KUBECONFIG_FILE"

timeout 5 sh -c "while ! test -f $KUBECONFIG_FILE; do sleep 0.1; done"
timeout 30 sh -c "while ! ${KUBEBUILDER_ASSETS}/kubectl get all 2>/dev/null | grep -q 'service/kubernetes'; do sleep 0.5; done"

kill $PID
wait $PID 2>/dev/null || true

./envtest-start --users 2 "$KUBECONFIG_FILE" &
PID=$!
export KUBECONFIG="$KUBECONFIG_FILE"

timeout 5 sh -c "while ! test -f /tmp/user1-kubeconfig || ! test -f /tmp/user2-kubeconfig || ! test -f $KUBECONFIG_FILE; do sleep 0.1; done"
ls /tmp/user1-kubeconfig /tmp/user2-kubeconfig "$KUBECONFIG_FILE"

kill $PID
wait $PID 2>/dev/null || true
