package doctor

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wtf-cli/wtf-cli/internal/config"
)

func TestDoctorRunWithMockOllamaAndTempProject(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": []map[string]string{
					{"name": "qwen2.5-coder:7b"},
					{"name": "llama3.2:latest"},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/demo\n"), 0o644)

	t.Setenv("HTTP_PROXY", "http://alice:SecretProxyPass99@proxy.local:8080")

	cfg := config.Default()
	cfg.OllamaURL = srv.URL

	rep := Run(context.Background(), cfg, Options{
		WorkDir:    tmp,
		RunAI:      true,
		RunEnv:     true,
		RunDeps:    true,
		RunNetwork: true,
		DNSHost:    "localhost",
	})

	if len(rep.Checks) == 0 {
		t.Fatal("expected diagnostic checks")
	}

	foundOllamaOK := false
	foundGoModWarn := false
	for _, c := range rep.Checks {
		if strings.Contains(c.Detail, "SecretProxyPass99") {
			t.Fatalf("proxy secret leaked in doctor output: %s", c.Detail)
		}
		if c.Name == "Local Ollama" && c.Status == StatusOK {
			foundOllamaOK = true
		}
		if c.Name == "Go Modules" && c.Status == StatusWarn {
			foundGoModWarn = true
		}
	}
	if !foundOllamaOK {
		t.Fatal("expected Local Ollama check to be OK")
	}
	if !foundGoModWarn {
		t.Fatal("expected missing go.sum warning")
	}
}
