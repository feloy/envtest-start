#!/bin/bash
set -euo pipefail

export KUBEBUILDER_ASSETS=$(setup-envtest use -p path)

KUBECONFIG_FILE="/tmp/my-custom-kubeconfig-file"
MGMT_PORT=10260

go build -o envtest-start main.go

./envtest-start --fake-kubelet "$KUBECONFIG_FILE" &
PID=$!
export KUBECONFIG="$KUBECONFIG_FILE"

timeout 5 sh -c "while ! test -f $KUBECONFIG_FILE; do sleep 0.1; done"
timeout 30 sh -c "while ! ${KUBEBUILDER_ASSETS}/kubectl get all 2>/dev/null | grep -q 'service/kubernetes'; do sleep 0.5; done"

KUBECTL="${KUBEBUILDER_ASSETS}/kubectl"

$KUBECTL apply -f - <<EOF
apiVersion: v1
kind: Node
metadata:
  name: fake-node
status:
  addresses:
  - type: InternalIP
    address: 127.0.0.1
EOF

$KUBECTL apply -f - <<EOF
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
$KUBECTL patch pod mypod --subresource=status --type=merge -p '{"status":{"phase":"Running"}}'

# Inject log lines
curl -s -X POST "http://127.0.0.1:${MGMT_PORT}/inject/default/mypod/mycontainer" -d $'line1\nline2\nline3'

# Verify kubectl logs returns injected lines
OUTPUT=$(${KUBEBUILDER_ASSETS}/kubectl logs -n default mypod -c mycontainer)
echo "$OUTPUT" | grep -q 'line1'
echo "$OUTPUT" | grep -q 'line2'
echo "$OUTPUT" | grep -q 'line3'

# Verify --tail
OUTPUT=$(${KUBEBUILDER_ASSETS}/kubectl logs -n default mypod -c mycontainer --tail=1)
test "$(echo "$OUTPUT" | wc -l)" -eq 1
echo "$OUTPUT" | grep -q 'line3'

# Inject previous container logs
curl -s -X POST "http://127.0.0.1:${MGMT_PORT}/inject/default/mypod/mycontainer?previous=true" -d 'previous-line'

# Verify --previous returns previous logs
OUTPUT=$(${KUBEBUILDER_ASSETS}/kubectl logs -n default mypod -c mycontainer --previous)
echo "$OUTPUT" | grep -q 'previous-line'

# Verify previous logs are not in current logs
OUTPUT=$(${KUBEBUILDER_ASSETS}/kubectl logs -n default mypod -c mycontainer)
! echo "$OUTPUT" | grep -q 'previous-line'

# Verify --timestamps prepends a timestamp to each line
OUTPUT=$(${KUBEBUILDER_ASSETS}/kubectl logs -n default mypod -c mycontainer --timestamps)
echo "$OUTPUT" | grep -qE '^[0-9]{4}-[0-9]{2}-[0-9]{2}T.+ line1'

# Verify --since filters old entries
curl -s -X POST "http://127.0.0.1:${MGMT_PORT}/inject/default/mypod/mycontainer2" -d $'old-line'
sleep 5
curl -s -X POST "http://127.0.0.1:${MGMT_PORT}/inject/default/mypod/mycontainer2" -d $'recent-line'
OUTPUT=$(${KUBEBUILDER_ASSETS}/kubectl logs -n default mypod -c mycontainer2 --since=3s)
echo "$OUTPUT" | grep -q 'recent-line'
! echo "$OUTPUT" | grep -q 'old-line'

# Verify --follow streams new lines
FOLLOW_OUTPUT=$(mktemp)
${KUBEBUILDER_ASSETS}/kubectl logs -n default mypod -c mycontainer3 --follow > "$FOLLOW_OUTPUT" &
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
OUTPUT=$(${KUBEBUILDER_ASSETS}/kubectl logs -n default mypod -c mycontainer)
test -z "$OUTPUT"

kill $PID
wait $PID 2>/dev/null || true
