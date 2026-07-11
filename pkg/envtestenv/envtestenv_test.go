package envtestenv

import (
	"errors"
	"os"
	"testing"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// --- mocks ---

type mockUser struct {
	kubeConfigFunc func() ([]byte, error)
}

func (m *mockUser) KubeConfig() ([]byte, error) { return m.kubeConfigFunc() }

type mockEnv struct {
	startFunc   func() (*rest.Config, error)
	stopFunc    func() error
	addUserFunc func(envtest.User, *rest.Config) (authenticatedUser, error)
}

func (m *mockEnv) Start() (*rest.Config, error) { return m.startFunc() }
func (m *mockEnv) Stop() error                  { return m.stopFunc() }
func (m *mockEnv) AddUser(user envtest.User, cfg *rest.Config) (authenticatedUser, error) {
	return m.addUserFunc(user, cfg)
}

// --- Start ---

func TestStart_StoresConfigAndReturnsIt(t *testing.T) {
	want := &rest.Config{Host: "https://127.0.0.1:6443"}
	env := &envTestEnv{testEnv: &mockEnv{startFunc: func() (*rest.Config, error) { return want, nil }}}

	got, err := env.Start()
	if err != nil {
		t.Fatalf("Start() unexpected error: %v", err)
	}
	if got != want {
		t.Errorf("Start() returned wrong config")
	}
	if env.cfg != want {
		t.Error("Start() did not store cfg on the struct")
	}
}

func TestStart_PropagatesError(t *testing.T) {
	wantErr := errors.New("start failed")
	env := &envTestEnv{testEnv: &mockEnv{startFunc: func() (*rest.Config, error) { return nil, wantErr }}}

	_, err := env.Start()
	if !errors.Is(err, wantErr) {
		t.Errorf("Start() error = %v, want %v", err, wantErr)
	}
}

// --- Stop ---

func TestStop_DelegatesAndReturnsNil(t *testing.T) {
	called := false
	env := &envTestEnv{testEnv: &mockEnv{stopFunc: func() error { called = true; return nil }}}

	if err := env.Stop(); err != nil {
		t.Fatalf("Stop() unexpected error: %v", err)
	}
	if !called {
		t.Error("Stop() did not call the underlying Stop()")
	}
}

func TestStop_PropagatesError(t *testing.T) {
	wantErr := errors.New("stop failed")
	env := &envTestEnv{testEnv: &mockEnv{stopFunc: func() error { return wantErr }}}

	if err := env.Stop(); !errors.Is(err, wantErr) {
		t.Errorf("Stop() error = %v, want %v", err, wantErr)
	}
}

// --- WriteKubeconfig ---

func TestWriteKubeconfig_WritesCorrectFields(t *testing.T) {
	f, err := os.CreateTemp("", "kubeconfig-*")
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	defer os.Remove(f.Name())

	env := &envTestEnv{cfg: &rest.Config{
		Host: "https://127.0.0.1:6443",
		TLSClientConfig: rest.TLSClientConfig{
			CAData:   []byte("ca-data"),
			CertData: []byte("cert-data"),
			KeyData:  []byte("key-data"),
		},
	}}

	if err := env.WriteKubeconfig(f.Name()); err != nil {
		t.Fatalf("WriteKubeconfig() unexpected error: %v", err)
	}

	loaded, err := clientcmd.LoadFromFile(f.Name())
	if err != nil {
		t.Fatalf("LoadFromFile() error: %v", err)
	}

	if loaded.CurrentContext != "envtest" {
		t.Errorf("CurrentContext = %q, want %q", loaded.CurrentContext, "envtest")
	}

	cluster, ok := loaded.Clusters["envtest"]
	if !ok {
		t.Fatal("cluster 'envtest' not found in kubeconfig")
	}
	if cluster.Server != "https://127.0.0.1:6443" {
		t.Errorf("cluster.Server = %q, want %q", cluster.Server, "https://127.0.0.1:6443")
	}
	if string(cluster.CertificateAuthorityData) != "ca-data" {
		t.Errorf("cluster.CAData = %q, want %q", cluster.CertificateAuthorityData, "ca-data")
	}

	ctx, ok := loaded.Contexts["envtest"]
	if !ok {
		t.Fatal("context 'envtest' not found in kubeconfig")
	}
	if ctx.Cluster != "envtest" || ctx.AuthInfo != "envtest" {
		t.Errorf("context Cluster=%q AuthInfo=%q, want both 'envtest'", ctx.Cluster, ctx.AuthInfo)
	}

	auth, ok := loaded.AuthInfos["envtest"]
	if !ok {
		t.Fatal("authinfo 'envtest' not found in kubeconfig")
	}
	if string(auth.ClientCertificateData) != "cert-data" {
		t.Errorf("auth.CertData = %q, want %q", auth.ClientCertificateData, "cert-data")
	}
	if string(auth.ClientKeyData) != "key-data" {
		t.Errorf("auth.KeyData = %q, want %q", auth.ClientKeyData, "key-data")
	}
}

func TestWriteKubeconfig_FailsOnBadPath(t *testing.T) {
	env := &envTestEnv{cfg: &rest.Config{Host: "https://127.0.0.1:6443"}}
	if err := env.WriteKubeconfig("/no/such/dir/kubeconfig"); err == nil {
		t.Error("WriteKubeconfig() expected error for bad path, got nil")
	}
}

// --- AddUser ---

func TestAddUser_ReturnsKubeconfig(t *testing.T) {
	want := []byte("kubeconfig-bytes")
	env := &envTestEnv{testEnv: &mockEnv{
		addUserFunc: func(user envtest.User, _ *rest.Config) (authenticatedUser, error) {
			if user.Name != "alice" {
				t.Errorf("AddUser called with name=%q, want %q", user.Name, "alice")
			}
			return &mockUser{kubeConfigFunc: func() ([]byte, error) { return want, nil }}, nil
		},
	}}

	got, err := env.AddUser("alice")
	if err != nil {
		t.Fatalf("AddUser() unexpected error: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("AddUser() = %q, want %q", got, want)
	}
}

func TestAddUser_PropagatesAddUserError(t *testing.T) {
	wantErr := errors.New("add user failed")
	env := &envTestEnv{testEnv: &mockEnv{
		addUserFunc: func(_ envtest.User, _ *rest.Config) (authenticatedUser, error) {
			return nil, wantErr
		},
	}}

	_, err := env.AddUser("alice")
	if !errors.Is(err, wantErr) {
		t.Errorf("AddUser() error = %v, want %v", err, wantErr)
	}
}

func TestAddUser_PropagatesKubeConfigError(t *testing.T) {
	wantErr := errors.New("kubeconfig failed")
	env := &envTestEnv{testEnv: &mockEnv{
		addUserFunc: func(_ envtest.User, _ *rest.Config) (authenticatedUser, error) {
			return &mockUser{kubeConfigFunc: func() ([]byte, error) { return nil, wantErr }}, nil
		},
	}}

	_, err := env.AddUser("alice")
	if !errors.Is(err, wantErr) {
		t.Errorf("AddUser() error = %v, want %v", err, wantErr)
	}
}
