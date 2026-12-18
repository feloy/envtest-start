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
	Command      []string      `json:"command"`
	TTY          bool          `json:"tty"`
	TerminalSize *terminalSize `json:"terminalSize,omitempty"`
}

type terminalSize struct {
	Width  uint16 `json:"width"`
	Height uint16 `json:"height"`
}

const maxExecCallsPerTarget = 1000

type execHistory struct {
	mu     sync.Mutex
	calls  map[execTarget][]*execCall
	active map[execTarget]*execCall
}

func (h *execHistory) record(call *execCall, trackSize bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.calls == nil {
		h.calls = make(map[execTarget][]*execCall)
		h.active = make(map[execTarget]*execCall)
	}
	target := call.execTarget
	calls := append(h.calls[target], call)
	if len(calls) > maxExecCallsPerTarget {
		calls = slices.Clone(calls[len(calls)-maxExecCallsPerTarget:])
	}
	h.calls[target] = calls
	if trackSize {
		if previous := h.active[target]; previous != nil {
			previous.TerminalSize = nil
		}
		h.active[target] = call
	}
}

func (h *execHistory) resize(call *execCall, size remotecommand.TerminalSize) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active[call.execTarget] == call {
		call.TerminalSize = &terminalSize{Width: size.Width, Height: size.Height}
	}
}

func (h *execHistory) finish(call *execCall) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active[call.execTarget] == call {
		call.TerminalSize = nil
		delete(h.active, call.execTarget)
	}
}

func (h *execHistory) list(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	history := h.calls[targetFromRequest(r)]
	calls := make([]execCall, len(history))
	for i, call := range history {
		calls[i] = *call
	}
	h.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(calls)
}

func (h *execHistory) clear(w http.ResponseWriter, r *http.Request) {
	target := targetFromRequest(r)
	h.mu.Lock()
	delete(h.calls, target)
	delete(h.active, target)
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
	call := &execCall{execTarget: s.target, Command: slices.Clone(command), TTY: tty}
	trackSize := tty && stdin != nil && resize != nil
	s.history.record(call, trackSize)
	if trackSize {
		defer s.history.finish(call)
	}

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
		case size, ok := <-resize:
			if !ok {
				resize = nil
				continue
			}
			s.history.resize(call, size)
		}
	}
}
