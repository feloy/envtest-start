//go:build integration

package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	protocol "k8s.io/apimachinery/pkg/util/remotecommand"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/tools/clientcmd"
	transport "k8s.io/client-go/transport/websocket"
)

const callHistoryURL = "http://127.0.0.1:10260/exec-calls/default/mypod/mycontainer"

type terminalSize struct {
	Width, Height uint16
}

type execCall struct {
	Namespace, Pod, Container string
	Command                   []string
	TTY                       bool
	TerminalSize              *terminalSize
}

func execHistoryRequest(t *testing.T, ctx context.Context, method string, status int) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, method, callHistoryURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != status {
		resp.Body.Close()
		t.Fatalf("%s exec-calls returned %s", method, resp.Status)
	}
	return resp
}

func readExecCalls(t *testing.T, ctx context.Context) []execCall {
	t.Helper()
	resp := execHistoryRequest(t, ctx, http.MethodGet, http.StatusOK)
	defer resp.Body.Close()
	var calls []execCall
	if err := json.NewDecoder(resp.Body).Decode(&calls); err != nil {
		t.Fatal(err)
	}
	return calls
}

func readStdout(t *testing.T, conn *websocket.Conn, want string) {
	t.Helper()
	var got []byte
	for len(got) < len(want) {
		_, frame, err := conn.ReadMessage()
		if err != nil {
			t.Fatal(err)
		}
		if len(frame) == 0 || frame[0] != protocol.StreamStdOut {
			t.Fatalf("unexpected frame %q", frame)
		}
		got = append(got, frame[1:]...)
	}
	if string(got) != want {
		t.Fatalf("stdout = %q, want %q", got, want)
	}
}

func TestTerminalExec(t *testing.T) {
	cfg, err := clientcmd.BuildConfigFromFlags("", os.Getenv("KUBECONFIG"))
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := url.JoinPath(cfg.Host, "api/v1/namespaces/default/pods/mypod/exec")
	if err != nil {
		t.Fatal(err)
	}
	execHistoryRequest(t, t.Context(), http.MethodDelete, http.StatusNoContent).Body.Close()
	var commands [][]string
	for _, tc := range []struct {
		version string
		command []string
	}{
		{protocol.StreamProtocolV5Name, []string{"psql", "-U", "report user", ""}},
		{protocol.StreamProtocolV4Name, []string{"/bin/sh", "-c", "if command -v bash >/dev/null 2>&1; then bash; else sh; fi"}},
	} {
		t.Run(tc.version, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			query := url.Values{
				"container": {"mycontainer"}, "command": tc.command,
				"stdin": {"true"}, "stdout": {"true"}, "stderr": {"true"}, "tty": {"true"},
			}
			req, err := http.NewRequestWithContext(ctx, "GET", endpoint+"?"+query.Encode(), nil)
			if err != nil {
				t.Fatal(err)
			}
			rt, upgrader, err := transport.RoundTripperFor(cfg)
			if err != nil {
				t.Fatal(err)
			}
			conn, err := transport.Negotiate(rt, upgrader, req, tc.version)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			deadline, _ := ctx.Deadline()
			conn.SetReadDeadline(deadline)
			conn.SetWriteDeadline(deadline)
			readStdout(t, conn, "Connected\r\n")

			commands = append(commands, tc.command)
			calls := readExecCalls(t, ctx)
			if len(calls) != len(commands) {
				t.Fatalf("got %d calls, want %d", len(calls), len(commands))
			}
			for j, call := range calls {
				if call.Namespace != "default" || call.Pod != "mypod" || call.Container != "mycontainer" || !call.TTY || !slices.Equal(call.Command, commands[j]) || call.TerminalSize != nil {
					t.Fatalf("unexpected call %d: %+v", j, call)
				}
			}
			current := len(calls) - 1
			for _, want := range []terminalSize{{Width: 100, Height: 30}, {Width: 92, Height: 18}} {
				frame := append([]byte{protocol.StreamResize}, fmt.Sprintf(`{"Width":%d,"Height":%d}`, want.Width, want.Height)...)
				if err := conn.WriteMessage(websocket.BinaryMessage, frame); err != nil {
					t.Fatal(err)
				}
				var got *terminalSize
				err := wait.PollUntilContextCancel(ctx, 10*time.Millisecond, true, func(ctx context.Context) (bool, error) {
					calls := readExecCalls(t, ctx)
					if len(calls) != len(commands) {
						return false, fmt.Errorf("got %d calls, want %d", len(calls), len(commands))
					}
					got = calls[current].TerminalSize
					return got != nil && *got == want, nil
				})
				if err != nil {
					t.Fatalf("terminal size = %v, want %+v: %v", got, want, err)
				}
			}
			if err := conn.WriteMessage(websocket.BinaryMessage, []byte{protocol.StreamStdIn, 'x'}); err != nil {
				t.Fatal(err)
			}
			readStdout(t, conn, "x")
			if tc.version == protocol.StreamProtocolV5Name {
				if err := conn.WriteMessage(websocket.BinaryMessage, []byte{protocol.StreamClose, protocol.StreamStdIn}); err != nil {
					t.Fatal(err)
				}
				_, frame, err := conn.ReadMessage()
				var status metav1.Status
				if err != nil || len(frame) == 0 || frame[0] != protocol.StreamErr || json.Unmarshal(frame[1:], &status) != nil || status.Status != metav1.StatusSuccess {
					t.Fatalf("expected successful exec status, got %q (%v)", frame, err)
				}
				closedCalls := readExecCalls(t, ctx)
				if len(closedCalls) != len(calls) || closedCalls[current].TerminalSize != nil {
					t.Fatalf("unexpected exec history after closing stdin: %+v", closedCalls)
				}
			}
		})
	}
}
