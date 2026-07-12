package handlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/feloy/envtest-start/pkg/logstore"
)

func TestInject(t *testing.T) {
	h, s := newTestHandler()

	body := strings.NewReader("line1\nline2\n")
	req := httptest.NewRequest("POST", "/inject/default/mypod/app", body)
	w := httptest.NewRecorder()
	h.ManagementHandler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	if got := w.Body.String(); got != `{"injected":2}` {
		t.Fatalf("body = %q, want %q", got, `{"injected":2}`)
	}

	entries := s.Get(testKey, false)
	if len(entries) != 2 {
		t.Fatalf("store has %d entries, want 2", len(entries))
	}
}

func TestInject_Previous(t *testing.T) {
	h, s := newTestHandler()

	body := strings.NewReader("old-line")
	req := httptest.NewRequest("POST", "/inject/default/mypod/app?previous=true", body)
	w := httptest.NewRecorder()
	h.ManagementHandler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}

	entries := s.Get(testKey, true)
	if len(entries) != 1 || entries[0].Line != "old-line" {
		t.Fatalf("previous store = %v, want [old-line]", entries)
	}
}

func TestInject_EmptyBody(t *testing.T) {
	h, _ := newTestHandler()

	req := httptest.NewRequest("POST", "/inject/default/mypod/app", strings.NewReader(""))
	w := httptest.NewRecorder()
	h.ManagementHandler().ServeHTTP(w, req)

	if got := w.Body.String(); got != `{"injected":0}` {
		t.Fatalf("body = %q, want %q", got, `{"injected":0}`)
	}
}

func TestClear(t *testing.T) {
	h, s := newTestHandler()
	inject(s, testKey, []string{"data"})

	req := httptest.NewRequest("DELETE", "/clear/default/mypod/app", nil)
	w := httptest.NewRecorder()
	h.ManagementHandler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if got := w.Body.String(); got != `{"cleared":true}` {
		t.Fatalf("body = %q", got)
	}

	entries := s.Get(testKey, false)
	if len(entries) != 0 {
		t.Fatalf("store still has %d entries after clear", len(entries))
	}
}

func TestClear_Previous(t *testing.T) {
	h, s := newTestHandler()
	now := time.Now()
	s.Append(testKey, []logstore.LogEntry{{Timestamp: now, Line: "old"}}, true)

	req := httptest.NewRequest("DELETE", "/clear/default/mypod/app?previous=true", nil)
	w := httptest.NewRecorder()
	h.ManagementHandler().ServeHTTP(w, req)

	entries := s.Get(testKey, true)
	if len(entries) != 0 {
		t.Fatalf("previous store still has %d entries after clear", len(entries))
	}
}

func TestInjectThenFetch(t *testing.T) {
	h, _ := newTestHandler()
	mgmt := h.ManagementHandler()
	kubelet := h.KubeletHandler()

	injectReq := httptest.NewRequest("POST", "/inject/ns/pod/ctr", strings.NewReader("line-a\nline-b"))
	injectW := httptest.NewRecorder()
	mgmt.ServeHTTP(injectW, injectReq)

	fetchReq := httptest.NewRequest("GET", "/containerLogs/ns/pod/ctr", nil)
	fetchW := httptest.NewRecorder()
	kubelet.ServeHTTP(fetchW, fetchReq)

	body, _ := io.ReadAll(fetchW.Body)
	if string(body) != "line-a\nline-b\n" {
		t.Fatalf("fetched = %q, want %q", body, "line-a\nline-b\n")
	}
}
