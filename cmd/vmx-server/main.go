package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alysnnix/vmx/internal/controlplane"
)

func main() {
	addr := flag.String("addr", envOr("VMX_SERVER_ADDR", ":8080"), "HTTP listen address")
	publicURL := flag.String("public-url", os.Getenv("VMX_PUBLIC_URL"), "public base URL for webhooks and GitHub App manifest")
	webhookSecret := flag.String("webhook-secret", os.Getenv("VMX_WEBHOOK_SECRET"), "GitHub webhook HMAC secret")
	authToken := flag.String("auth-token", os.Getenv("VMX_AUTH_TOKEN"), "shared bearer token for daemon WebSocket connections")
	ghToken := flag.String("github-token", envOr("GITHUB_TOKEN", os.Getenv("GH_TOKEN")), "GitHub token for JIT runner generation and VMX_ONLINE sync")
	reposCSV := flag.String("repos", os.Getenv("VMX_MANAGED_REPOS"), "comma-separated owner/repo list to sync VMX_ONLINE")
	flag.Parse()

	var repos []string
	for _, r := range strings.Split(*reposCSV, ",") {
		if r = strings.TrimSpace(r); r != "" {
			repos = append(repos, r)
		}
	}

	var ghClient controlplane.GitHubClient
	if *ghToken != "" {
		ghClient = &controlplane.RESTGitHubClient{Token: *ghToken}
	}

	logger := log.New(os.Stdout, "[vmx-server] ", log.LstdFlags)
	cp := controlplane.New(controlplane.Config{
		PublicURL:     *publicURL,
		WebhookSecret: *webhookSecret,
		AuthToken:     *authToken,
		ManagedRepos:  repos,
		GitHub:        ghClient,
		Logger:        logger,
	})

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           cp.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Printf("listening on %s (manifest setup: %s/setup/manifest)", *addr, strings.TrimRight(*publicURL, "/"))
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatalf("listen failed: %v", err)
		}
	}()

	<-ctx.Done()
	logger.Printf("draining active jobs and shutting down...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = cp.BeginDrain(shutCtx)
	_ = httpSrv.Shutdown(shutCtx)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
