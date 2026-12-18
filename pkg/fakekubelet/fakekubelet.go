package fakekubelet

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"

	"github.com/feloy/envtest-start/pkg/handlers"
	"github.com/feloy/envtest-start/pkg/logstore"
	"github.com/feloy/envtest-start/pkg/tlsutil"
)

type Interface interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

type tlsConfigGenerator interface {
	GenerateSelfSignedTLSConfig() (*tls.Config, error)
}

type fakeKubelet struct {
	kubeletPort    int
	managementPort int
	nodeName       string
	tlsGen         tlsConfigGenerator

	kubeletServer    *http.Server
	managementServer *http.Server
	cancelSessions   context.CancelFunc
}

type Option func(*fakeKubelet)

func WithKubeletPort(port int) Option    { return func(fk *fakeKubelet) { fk.kubeletPort = port } }
func WithManagementPort(port int) Option { return func(fk *fakeKubelet) { fk.managementPort = port } }
func WithNodeName(name string) Option    { return func(fk *fakeKubelet) { fk.nodeName = name } }

func New(opts ...Option) Interface {
	fk := &fakeKubelet{
		kubeletPort:    10250,
		managementPort: 10260,
		nodeName:       "fake-node",
		tlsGen:         tlsutil.New(),
	}
	for _, o := range opts {
		o(fk)
	}
	return fk
}

func (fk *fakeKubelet) Start(ctx context.Context) error {
	if fk.cancelSessions != nil {
		return errors.New("fake kubelet already started")
	}

	tlsCfg, err := fk.tlsGen.GenerateSelfSignedTLSConfig()
	if err != nil {
		return fmt.Errorf("generating TLS config: %w", err)
	}

	store := logstore.New()
	h := handlers.New(store)

	fk.kubeletServer = &http.Server{
		Addr:      fmt.Sprintf("127.0.0.1:%d", fk.kubeletPort),
		Handler:   h.KubeletHandler(),
		TLSConfig: tlsCfg,
	}
	fk.managementServer = &http.Server{
		Addr:    fmt.Sprintf("127.0.0.1:%d", fk.managementPort),
		Handler: h.ManagementHandler(),
	}

	kubeletLn, err := net.Listen("tcp", fk.kubeletServer.Addr)
	if err != nil {
		return fmt.Errorf("listening on kubelet port: %w", err)
	}
	mgmtLn, err := net.Listen("tcp", fk.managementServer.Addr)
	if err != nil {
		kubeletLn.Close()
		return fmt.Errorf("listening on management port: %w", err)
	}

	// Shutdown does not close hijacked exec connections.
	sessionCtx, cancel := context.WithCancel(ctx)
	fk.cancelSessions = cancel
	fk.kubeletServer.BaseContext = func(net.Listener) context.Context { return sessionCtx }
	go fk.kubeletServer.ServeTLS(kubeletLn, "", "")
	go fk.managementServer.Serve(mgmtLn)

	return nil
}

func (fk *fakeKubelet) Stop(ctx context.Context) error {
	var firstErr error
	if fk.cancelSessions != nil {
		fk.cancelSessions()
		fk.cancelSessions = nil
	}
	if fk.kubeletServer != nil {
		if err := fk.kubeletServer.Shutdown(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if fk.managementServer != nil {
		if err := fk.managementServer.Shutdown(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
