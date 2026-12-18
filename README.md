# envtest-start

`envtest-start` is a cli written in Go which starts an "envtest" environment (an API server + etcd) and creates a kubeconfig file
named `envtest-kubeconfig` in the TMP directory of the system, or in the file passed as first argument of the command.

```bash
go build -o envtest-start main.go 

./envtest-start /path/to/kubeconfig
Kubeconfig written to: /path/to/kubeconfig
You can use it with: export KUBECONFIG=/path/to/kubeconfig
```

## Prerequisites

Install `setup-envtest`, install a version of envtest and set in `KUBEBUILDER_ASSETS` the path in which it is installed:

```bash
go install sigs.k8s.io/controller-runtime/tools/setup-envtest@release-0.22
export KUBEBUILDER_ASSETS=$(setup-envtest use -p path)
```

## Fake kubelet

Pass `--fake-kubelet` to start two local servers for testing container logs and terminal connections.

```bash
./envtest-start --fake-kubelet /path/to/kubeconfig
```

| Server | Address | Protocol | Purpose |
|---|---|---|---|
| Kubelet | `127.0.0.1:10250` | HTTPS (self-signed) | Serves `/containerLogs/…` and `/exec/…` through the Kubernetes API server |
| Management | `127.0.0.1:10260` | HTTP | Lets test scripts inject logs and inspect or clear exec calls |

Ports are configurable with `--kubelet-port` and `--management-port`.

### Testing terminal connections

Assign the test pod to a Node whose InternalIP is `127.0.0.1` and whose kubelet port
matches the fake server. Set the pod status to Running for `kubectl exec`. The
[integration test](tests/integration-tests-fake-kubelet.sh) creates both resources.

Clear the container's call history, then open a terminal through the dashboard or with
`kubectl`. Each connection prints `Connected`, echoes stdin, and accepts terminal resize
events. The fake records any requested executable and arguments without running a process.

```bash
curl -X DELETE http://127.0.0.1:10260/exec-calls/default/mypod/mycontainer
kubectl exec -it mypod -c mycontainer -- psql -U 'report user'
```

While the terminal is open, a test can fetch the history from the management server.
Calls appear in connection order and remain available after disconnect. Arguments with
spaces and empty arguments each keep their own place in the array.
After the fake kubelet receives a resize event, the latest TTY session for the container
reports `terminalSize.width` in columns and `terminalSize.height` in rows. Poll the history
after resizing to wait for the new dimensions to arrive. The size is omitted after the session ends.

```bash
curl -s http://127.0.0.1:10260/exec-calls/default/mypod/mycontainer
# [{"namespace":"default","pod":"mypod","container":"mycontainer","command":["psql","-U","report user"],"tty":true,"terminalSize":{"width":100,"height":30}}]
```

Closing the client or its stdin stream ends the session. For a one-shot test, omit
`-it` to receive the greeting and a successful exit status with `tty: false` in the history.

### Injecting logs

```bash
# Inject two lines for default/mypod/mycontainer
curl -X POST http://localhost:10260/inject/default/mypod/mycontainer \
     -d $'first line\nsecond line'
# {"injected":2}

# Inject into the "previous run" store
curl -X POST 'http://localhost:10260/inject/default/mypod/mycontainer?previous=true' \
     -d 'crashed here'
```

### Fetching logs

```bash
# One-shot fetch (same as kubectl logs)
kubectl logs mypod -n default -c mycontainer

# Stream new lines as they arrive (follow mode)
kubectl logs -f mypod -n default -c mycontainer

# Previous container run
kubectl logs --previous mypod -n default -c mycontainer

# Last 5 lines, with timestamps
kubectl logs --tail=5 --timestamps mypod -n default -c mycontainer
```

### Clearing logs

```bash
curl -X DELETE http://localhost:10260/clear/default/mypod/mycontainer
# {"cleared":true}
```

The full API reference is in [`openapi.yaml`](openapi.yaml).
