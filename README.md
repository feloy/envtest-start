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

## Fake kubelet log server

Pass `--fake-kubelet` to start two additional local servers that let tests exercise
`kubectl logs` against injected fake log data:

```bash
./envtest-start --fake-kubelet /path/to/kubeconfig
```

| Server | Address | Protocol | Purpose |
|---|---|---|---|
| Kubelet | `127.0.0.1:10250` | HTTPS (self-signed) | Serves `GET /containerLogs/…` — proxied by the kube-apiserver for `kubectl logs` |
| Management | `127.0.0.1:10260` | HTTP | `POST /inject/…` and `DELETE /clear/…` for test scripts to control log data |

Ports are configurable with `--kubelet-port` and `--management-port`.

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
