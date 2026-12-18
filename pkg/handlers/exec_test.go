package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"k8s.io/client-go/tools/remotecommand"
)

type execOutput struct{ io.Writer }

func (execOutput) Close() error { return nil }

func TestExecHistory(t *testing.T) {
	h, _ := newTestHandler()
	history := &h.(*handlers).execs
	target := execTarget{"default", "mypod", "db"}
	sidecar := execTarget{"default", "mypod", "sidecar"}
	command := []string{"psql", "-U", "report user", ""}
	calls := []execCall{
		{target, command, true},
		{sidecar, []string{"/bin/ash"}, true},
		{target, []string{"/bin/bash"}, false},
	}
	for _, call := range calls {
		session := execSession{call.execTarget, history}
		if err := session.ExecInContainer(t.Context(), "", "", "", call.Command, nil, nil, nil, call.TTY, nil, 0); err != nil {
			t.Fatal(err)
		}
	}
	mgmt := h.ManagementHandler()
	path := "/exec-calls/default/mypod/"
	check := func(container string, want []execCall) {
		t.Helper()
		w := httptest.NewRecorder()
		mgmt.ServeHTTP(w, httptest.NewRequest("GET", path+container, nil))
		var got []execCall
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s calls = %#v, want %#v", container, got, want)
		}
	}
	check("db", []execCall{calls[0], calls[2]})
	w := httptest.NewRecorder()
	mgmt.ServeHTTP(w, httptest.NewRequest("DELETE", path+"db", nil))
	if w.Code != 204 {
		t.Fatalf("clear returned %d", w.Code)
	}
	check("db", []execCall{})
	check("sidecar", []execCall{calls[1]})
}

func TestExecRejectedRequests(t *testing.T) {
	h, _ := newTestHandler()
	for _, query := range []string{"output=1", "command=&output=1", "command=sh", "command=sh&output=1"} {
		w := httptest.NewRecorder()
		h.KubeletHandler().ServeHTTP(w, httptest.NewRequest("GET", "/exec/n/p/c?"+query, nil))
		if w.Code < 400 {
			t.Errorf("%s returned %d", query, w.Code)
		}
	}
	w := httptest.NewRecorder()
	h.ManagementHandler().ServeHTTP(w, httptest.NewRequest("GET", "/exec-calls/n/p/c", nil))
	if strings.TrimSpace(w.Body.String()) != "[]" {
		t.Errorf("rejected requests recorded: %s", w.Body.String())
	}
}

func TestExecStreams(t *testing.T) {
	s := execSession{history: &execHistory{calls: make(map[execTarget][]execCall)}}
	var out bytes.Buffer
	if err := s.ExecInContainer(t.Context(), "", "", "", []string{"sh"}, strings.NewReader("hello"), execOutput{&out}, nil, true, nil, 0); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "Connected\r\nhello" {
		t.Fatalf("output = %q", got)
	}
	failure := errors.New("stream failed")
	if err := s.ExecInContainer(t.Context(), "", "", "", []string{"sh"}, iotest.ErrReader(failure), nil, nil, true, nil, 0); !errors.Is(err, failure) {
		t.Fatalf("read error = %v", err)
	}
	reader, writer := io.Pipe()
	reader.CloseWithError(failure)
	if err := s.ExecInContainer(t.Context(), "", "", "", []string{"sh"}, nil, writer, nil, true, nil, 0); !errors.Is(err, failure) {
		t.Fatalf("write error = %v", err)
	}
}

func TestExecResizeAndCancellation(t *testing.T) {
	s := execSession{history: &execHistory{calls: make(map[execTarget][]execCall)}}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	in, writer := io.Pipe()
	defer writer.Close()
	resize := make(chan remotecommand.TerminalSize)
	done := make(chan error, 1)
	go func() { done <- s.ExecInContainer(ctx, "", "", "", []string{"sh"}, in, nil, nil, true, resize, 0) }()
	select {
	case resize <- remotecommand.TerminalSize{Width: 120, Height: 40}:
	case <-ctx.Done():
		t.Fatal("resize was not consumed")
	}
	close(resize)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("session stayed open after cancellation")
	}
}
