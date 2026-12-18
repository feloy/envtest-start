#!/bin/bash
set -euo pipefail

export KUBEBUILDER_ASSETS="${KUBEBUILDER_ASSETS:-$(setup-envtest use -p path)}"
export KUBECTL="${KUBEBUILDER_ASSETS}/kubectl"
TEST_DIR=$(mktemp -d)
export KUBECONFIG="$TEST_DIR/kubeconfig"
MGMT_PORT=10260

cleanup() {
  if [[ -n "${PID:-}" ]]; then
    kill "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
  fi
  rm -rf "$TEST_DIR"
}
trap cleanup EXIT

go build -o "$TEST_DIR/envtest-start" main.go
"$TEST_DIR/envtest-start" --fake-kubelet "$KUBECONFIG" &
PID=$!

timeout 30 sh -c 'until "$KUBECTL" get service kubernetes >/dev/null 2>&1; do sleep 0.2; done'

"$KUBECTL" apply -f - <<EOF
apiVersion: v1
kind: Node
metadata:
  name: fake-node
status:
  addresses:
  - type: InternalIP
    address: 127.0.0.1
EOF

"$KUBECTL" apply -f - <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: mypod
  namespace: default
spec:
  nodeName: fake-node
  containers:
  - name: mycontainer
    image: fake
  - name: mycontainer2
    image: fake
  - name: mycontainer3
    image: fake
EOF
"$KUBECTL" patch pod mypod --subresource=status --type=merge -p '{"status":{"phase":"Running"}}'

# Inject log lines
curl -s -X POST "http://127.0.0.1:${MGMT_PORT}/inject/default/mypod/mycontainer" -d $'line1\nline2\nline3'

# Verify kubectl logs returns injected lines
OUTPUT=$("$KUBECTL" logs -n default mypod -c mycontainer)
echo "$OUTPUT" | grep -q 'line1'
echo "$OUTPUT" | grep -q 'line2'
echo "$OUTPUT" | grep -q 'line3'

# Verify --tail
OUTPUT=$("$KUBECTL" logs -n default mypod -c mycontainer --tail=1)
test "$(echo "$OUTPUT" | wc -l)" -eq 1
echo "$OUTPUT" | grep -q 'line3'

# Inject previous container logs
curl -s -X POST "http://127.0.0.1:${MGMT_PORT}/inject/default/mypod/mycontainer?previous=true" -d 'previous-line'

# Verify --previous returns previous logs
OUTPUT=$("$KUBECTL" logs -n default mypod -c mycontainer --previous)
echo "$OUTPUT" | grep -q 'previous-line'

# Verify previous logs are not in current logs
OUTPUT=$("$KUBECTL" logs -n default mypod -c mycontainer)
! echo "$OUTPUT" | grep -q 'previous-line'

# Verify --timestamps prepends a timestamp to each line
OUTPUT=$("$KUBECTL" logs -n default mypod -c mycontainer --timestamps)
echo "$OUTPUT" | grep -qE '^[0-9]{4}-[0-9]{2}-[0-9]{2}T.+ line1'

# Verify --since filters old entries
curl -s -X POST "http://127.0.0.1:${MGMT_PORT}/inject/default/mypod/mycontainer2" -d $'old-line'
sleep 5
curl -s -X POST "http://127.0.0.1:${MGMT_PORT}/inject/default/mypod/mycontainer2" -d $'recent-line'
OUTPUT=$("$KUBECTL" logs -n default mypod -c mycontainer2 --since=3s)
echo "$OUTPUT" | grep -q 'recent-line'
! echo "$OUTPUT" | grep -q 'old-line'

# Verify --follow streams new lines
FOLLOW_OUTPUT="$TEST_DIR/follow.log"
"$KUBECTL" logs -n default mypod -c mycontainer3 --follow > "$FOLLOW_OUTPUT" &
FOLLOW_PID=$!
sleep 1
curl -s -X POST "http://127.0.0.1:${MGMT_PORT}/inject/default/mypod/mycontainer3" -d $'streamed-line'
sleep 1
kill $FOLLOW_PID
wait $FOLLOW_PID 2>/dev/null || true
grep -q 'streamed-line' "$FOLLOW_OUTPUT"
rm -f "$FOLLOW_OUTPUT"

# Clear logs
curl -s -X DELETE "http://127.0.0.1:${MGMT_PORT}/clear/default/mypod/mycontainer"

# Verify logs are cleared
OUTPUT=$("$KUBECTL" logs -n default mypod -c mycontainer)
test -z "$OUTPUT"

go test -tags=integration -count=1 ./tests -run '^TestTerminalExec$'

# Force the SPDY transport and verify a non-TTY session completes.
OUTPUT=$(KUBECTL_REMOTE_COMMAND_WEBSOCKETS=false "$KUBECTL" exec mypod -c mycontainer2 -- /bin/bash)
test "$OUTPUT" = $'Connected\r'
