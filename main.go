package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"syscall"

	"github.com/feloy/envtest-start/pkg/envtestenv"
)

func main() {
	users := flag.Int("users", 0, "add users to the testenv cluster, named user1, user2, user3, etc.")
	flag.Parse()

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

	fmt.Printf("Waiting for signal (Ctrl-C or kill %d) to stop...", os.Getpid())

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan
	fmt.Println("\nReceived signal, shutting down...")
}
