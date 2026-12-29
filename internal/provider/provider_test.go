package provider

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/wtf-cli/wtf-cli/internal/ai"
	"github.com/wtf-cli/wtf-cli/internal/config"
)

func TestResolveAutoPrefersOllama(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"models":[]}`))
	}))
	defer srv.Close()

	cfg := config.Default()
	cfg.OllamaURL = srv.URL
	cfg.CloudAPIKey = "sk-test-123"

	p, err := Resolve(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if p.Name() != "ollama" || p.IsCloud() {
		t.Fatalf("expected local ollama provider, got %s (cloud=%v)", p.Name(), p.IsCloud())
	}
}

func TestResolveLocalOnlyBlocksCloud(t *testing.T) {
	cfg := config.Default()
	cfg.Provider = "cloud"
	cfg.LocalOnly = true
	cfg.CloudAPIKey = "sk-test-123"

	_, err := Resolve(context.Background(), cfg)
	if !errors.Is(err, ai.ErrLocalOnlyBlocked) {
		t.Fatalf("expected ErrLocalOnlyBlocked, got %v", err)
	}
}
