package handlers

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	protocol "k8s.io/apimachinery/pkg/util/remotecommand"
	"k8s.io/client-go/tools/remotecommand"
	kubeletexec "k8s.io/kubelet/pkg/cri/streaming/remotecommand"
)

type execTarget struct {
	Namespace string `json:"namespace"`
	Pod       string `json:"pod"`
	Container string `json:"container"`
}

func targetFromRequest(r *http.Request) execTarget {
	return execTarget{Namespace: r.PathValue("namespace"), Pod: r.PathValue("podname"), Container: r.PathValue("containername")}
}

type execCall struct {
	execTarget
	Command []string `json:"command"`
	TTY     bool     `json:"tty"`
}

const maxExecCallsPerTarget = 1000

type execHistory struct {
	mu    sync.Mutex
	calls map[execTarget][]execCall
}

func (h *execHistory) record(call execCall) {
	h.mu.Lock()
	defer h.mu.Unlock()
	calls := append(h.calls[call.execTarget], call)
	if len(calls) > maxExecCallsPerTarget {
		calls = slices.Clone(calls[len(calls)-maxExecCallsPerTarget:])
	}
	h.calls[call.execTarget] = calls
}

func (h *execHistory) list(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	calls := append([]execCall{}, h.calls[targetFromRequest(r)]...)
	h.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(calls)
}

func (h *execHistory) clear(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	delete(h.calls, targetFromRequest(r))
	h.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) exec(w http.ResponseWriter, r *http.Request) {
	command := r.URL.Query()[corev1.ExecCommandParam]
	if len(command) == 0 || command[0] == "" {
		http.Error(w, "missing exec command", http.StatusBadRequest)
		return
	}
	opts, err := kubeletexec.NewOptions(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	target := targetFromRequest(r)
	session := execSession{target: target, history: &h.execs}
	kubeletexec.ServeExec(w, r, session, target.Pod, "", target.Container, command, opts,
		0, protocol.DefaultStreamCreationTimeout, protocol.SupportedStreamingProtocols)
}

type execSession struct {
	target  execTarget
	history *execHistory
}

func (s execSession) ExecInContainer(ctx context.Context, _ string, _ types.UID, _ string, command []string, stdin io.Reader, stdout, _ io.WriteCloser, tty bool, resize <-chan remotecommand.TerminalSize, _ time.Duration) error {
	s.history.record(execCall{execTarget: s.target, Command: slices.Clone(command), TTY: tty})

	var output io.Writer = io.Discard
	if stdout != nil {
		output = stdout
	}
	if _, err := io.WriteString(output, "Connected\r\n"); err != nil {
		return err
	}
	if stdin == nil {
		return nil
	}

	if c, ok := stdin.(io.Closer); ok {
		// Unblocks the copy goroutine below when the session ends.
		defer c.Close()
	}

	done := make(chan error, 1)
	go func() {
		_, err := io.Copy(output, stdin)
		done <- err
	}()
	for {
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			return nil
		case _, ok := <-resize:
			if !ok {
				resize = nil
			}
		}
	}
}
