package envtestenv

import (
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

// Interface defines the public API of the envtest environment.
type Interface interface {
	Start() (*rest.Config, error)
	Stop() error
	WriteKubeconfig(path string) error
	AddUser(name string) ([]byte, error)
}

// authenticatedUser abstracts the kubeconfig retrieval from envtest.AuthenticatedUser.
type authenticatedUser interface {
	KubeConfig() ([]byte, error)
}

// environment abstracts *envtest.Environment so it can be replaced in tests.
type environment interface {
	Start() (*rest.Config, error)
	Stop() error
	AddUser(user envtest.User, cfg *rest.Config) (authenticatedUser, error)
}

// envtestAdapter wraps *envtest.Environment to satisfy the environment interface.
type envtestAdapter struct {
	env *envtest.Environment
}

func (a *envtestAdapter) Start() (*rest.Config, error) { return a.env.Start() }
func (a *envtestAdapter) Stop() error                  { return a.env.Stop() }
func (a *envtestAdapter) AddUser(user envtest.User, cfg *rest.Config) (authenticatedUser, error) {
	return a.env.AddUser(user, cfg)
}

type envTestEnv struct {
	testEnv environment
	cfg     *rest.Config
}

// New returns a new envtest environment.
func New() Interface {
	return &envTestEnv{
		testEnv: &envtestAdapter{env: &envtest.Environment{}},
	}
}

func (e *envTestEnv) Start() (*rest.Config, error) {
	cfg, err := e.testEnv.Start()
	if err != nil {
		return nil, err
	}
	e.cfg = cfg
	return cfg, nil
}

func (e *envTestEnv) Stop() error {
	return e.testEnv.Stop()
}

func (e *envTestEnv) WriteKubeconfig(path string) error {
	kubeconfig := clientcmdapi.Config{
		Clusters: map[string]*clientcmdapi.Cluster{
			"envtest": {
				Server:                   e.cfg.Host,
				CertificateAuthorityData: e.cfg.CAData,
			},
		},
		Contexts: map[string]*clientcmdapi.Context{
			"envtest": {
				Cluster:  "envtest",
				AuthInfo: "envtest",
			},
		},
		AuthInfos: map[string]*clientcmdapi.AuthInfo{
			"envtest": {
				ClientCertificateData: e.cfg.CertData,
				ClientKeyData:         e.cfg.KeyData,
			},
		},
		CurrentContext: "envtest",
	}
	return clientcmd.WriteToFile(kubeconfig, path)
}

func (e *envTestEnv) AddUser(name string) ([]byte, error) {
	user, err := e.testEnv.AddUser(envtest.User{Name: name}, nil)
	if err != nil {
		return nil, err
	}
	return user.KubeConfig()
}
