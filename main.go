package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"syscall"

	"github.com/feloy/envtest-start/pkg/envtestenv"
	"github.com/feloy/envtest-start/pkg/fakekubelet"
)

func main() {
	users := flag.Int("users", 0, "add users to the testenv cluster, named user1, user2, user3, etc.")
	fakeKubeletFlag := flag.Bool("fake-kubelet", false, "start a fake kubelet for container logs and exec sessions")
	kubeletPort := flag.Int("kubelet-port", 10250, "port for the fake kubelet HTTPS server")
	managementPort := flag.Int("management-port", 10260, "port for the management HTTP server")
	nodeName := flag.String("node-name", "fake-node", "name of the fake node to register")
	flag.Parse()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var fk fakekubelet.Interface
	if *fakeKubeletFlag {
		fk = fakekubelet.New(
			fakekubelet.WithKubeletPort(*kubeletPort),
			fakekubelet.WithManagementPort(*managementPort),
			fakekubelet.WithNodeName(*nodeName),
		)
		if err := fk.Start(ctx); err != nil {
			log.Fatalf("Failed to start fake kubelet: %v", err)
		}
		defer fk.Stop(ctx)
	}

	env := envtestenv.New()

	_, err := env.Start()
	if err != nil {
		log.Fatalf("Failed to start testEnv: %v", err)
	}
	defer env.Stop()

	var kubeconfigPath string
	if len(flag.Args()) > 0 {
		kubeconfigPath = flag.Arg(0)
	} else {
		kubeconfigPath = filepath.Join(os.TempDir(), "envtest-kubeconfig")
	}

	err = env.WriteKubeconfig(kubeconfigPath)
	if err != nil {
		log.Fatalf("Failed to write kubeconfig: %v", err)
	}
	defer os.Remove(kubeconfigPath)

	fmt.Printf("Kubeconfig written to: %s\n", kubeconfigPath)
	fmt.Printf("You can use it with: export KUBECONFIG=%s\n", kubeconfigPath)

	if users != nil && *users > 0 {
		for i := 0; i < *users; i++ {
			kubeConfig, err := env.AddUser(fmt.Sprintf("user%d", i+1))
			if err != nil {
				log.Fatalf("Failed to create user: %v", err)
			}
			userKubeconfigPath := filepath.Join(path.Dir(kubeconfigPath), fmt.Sprintf("user%d-kubeconfig", i+1))
			err = os.WriteFile(userKubeconfigPath, kubeConfig, 0644)
			if err != nil {
				log.Fatalf("Failed to write kubeconfig: %v", err)
			}
			fmt.Printf("Kubeconfig for user%d written to: %s\n", i+1, userKubeconfigPath)
			defer os.Remove(userKubeconfigPath)
		}
	}

	if *fakeKubeletFlag {
		fmt.Printf("Fake kubelet started (node: %s)\n", *nodeName)
		fmt.Printf("  Kubelet HTTPS server: https://127.0.0.1:%d\n", *kubeletPort)
		fmt.Printf("  Management HTTP server: http://127.0.0.1:%d\n", *managementPort)
		fmt.Printf("  Inject logs:  curl -X POST http://127.0.0.1:%d/inject/{ns}/{pod}/{container} -d 'log line'\n", *managementPort)
		fmt.Printf("  Clear logs:   curl -X DELETE http://127.0.0.1:%d/clear/{ns}/{pod}/{container}\n", *managementPort)
		fmt.Printf("  Exec calls:   curl http://127.0.0.1:%d/exec-calls/{ns}/{pod}/{container}\n", *managementPort)
	}

	fmt.Printf("Waiting for signal (Ctrl-C or kill %d) to stop...", os.Getpid())

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan
	fmt.Println("\nReceived signal, shutting down...")
}
