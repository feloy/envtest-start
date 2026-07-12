package fakekubelet

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/feloy/envtest-start/pkg/tlsutil"
)

type mockTLSGen struct {
	cfg *tls.Config
	err error
}

func (m *mockTLSGen) GenerateSelfSignedTLSConfig() (*tls.Config, error) {
	return m.cfg, m.err
}

func mustTLSConfig(t *testing.T) *tls.Config {
	t.Helper()
	tu := tlsutil.New()
	cfg, err := tu.GenerateSelfSignedTLSConfig()
	if err != nil {
		t.Fatalf("TLS config: %v", err)
	}
	return cfg
}

func TestStart_TLSError(t *testing.T) {
	fk := &fakeKubelet{
		tlsGen: &mockTLSGen{err: errors.New("tls failed")},
	}
	if err := fk.Start(context.Background()); err == nil {
		t.Fatal("expected error from TLS generation")
	}
}

func TestStop_NilServers(t *testing.T) {
	fk := &fakeKubelet{}
	if err := fk.Stop(context.Background()); err != nil {
		t.Fatalf("Stop() on nil servers should not error, got: %v", err)
	}
}

func TestEndToEnd(t *testing.T) {
	fk := New(
		WithKubeletPort(18250),
		WithManagementPort(18260),
	).(*fakeKubelet)
	fk.tlsGen = &mockTLSGen{cfg: mustTLSConfig(t)}

	ctx := context.Background()
	if err := fk.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer fk.Stop(ctx)

	time.Sleep(50 * time.Millisecond)

	resp, err := http.Post(
		"http://127.0.0.1:18260/inject/default/mypod/app",
		"text/plain",
		strings.NewReader("hello\nworld"),
	)
	if err != nil {
		t.Fatalf("inject: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != `{"injected":2}` {
		t.Fatalf("inject response = %q", body)
	}

	client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp, err = client.Get("https://127.0.0.1:18250/containerLogs/default/mypod/app")
	if err != nil {
		t.Fatalf("fetch logs: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if got := string(body); got != "hello\nworld\n" {
		t.Fatalf("logs = %q, want %q", got, "hello\nworld\n")
	}
}

func TestKubeletPortConflict(t *testing.T) {
	fk1 := New(
		WithKubeletPort(18251),
		WithManagementPort(18261),
	).(*fakeKubelet)
	fk1.tlsGen = &mockTLSGen{cfg: mustTLSConfig(t)}

	ctx := context.Background()
	if err := fk1.Start(ctx); err != nil {
		t.Fatalf("fk1 Start: %v", err)
	}
	defer fk1.Stop(ctx)

	fk2 := New(
		WithKubeletPort(18251),
		WithManagementPort(18271),
	).(*fakeKubelet)
	fk2.tlsGen = &mockTLSGen{cfg: mustTLSConfig(t)}

	err := fk2.Start(ctx)
	if err == nil {
		fk2.Stop(ctx)
		t.Fatal("expected error for conflicting kubelet port")
	}
}

func TestManagementPortConflict(t *testing.T) {
	fk1 := New(
		WithKubeletPort(18252),
		WithManagementPort(18262),
	).(*fakeKubelet)
	fk1.tlsGen = &mockTLSGen{cfg: mustTLSConfig(t)}

	ctx := context.Background()
	if err := fk1.Start(ctx); err != nil {
		t.Fatalf("fk1 Start: %v", err)
	}
	defer fk1.Stop(ctx)

	fk2 := New(
		WithKubeletPort(18272),
		WithManagementPort(18262),
	).(*fakeKubelet)
	fk2.tlsGen = &mockTLSGen{cfg: mustTLSConfig(t)}

	err := fk2.Start(ctx)
	if err == nil {
		fk2.Stop(ctx)
		t.Fatal("expected error for conflicting management port")
	}
}
