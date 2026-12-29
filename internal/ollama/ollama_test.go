package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wtf-cli/wtf-cli/internal/ai"
)

func TestSelectModel(t *testing.T) {
	installed := []string{"mistral:latest", "llama3.2:3b", "qwen2.5-coder:7b"}
	m, err := SelectModel(installed, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m != "qwen2.5-coder:7b" {
		t.Fatalf("expected qwen2.5-coder:7b, got %q", m)
	}

	// Missing requested model should error, never pull automatically
	if _, err := SelectModel(installed, "nonexistent-model"); err == nil {
		t.Fatal("expected error for missing requested model")
	}

	// Empty list should error
	if _, err := SelectModel(nil, ""); err == nil {
		t.Fatal("expected error for empty model list")
	}
}

func TestOllamaGenerateMocked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": []map[string]string{
					{"name": "llama3.2:latest"},
				},
			})
		case "/api/chat":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model": "llama3.2:latest",
				"message": map[string]string{
					"role":    "assistant",
					"content": "PROBLEM: Missing package",
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	resp, err := client.Generate(context.Background(), ai.Request{
		SystemPrompt: "You are helpful.",
		UserPrompt:   "Explain error",
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if resp.Model != "llama3.2:latest" {
		t.Fatalf("expected llama3.2:latest, got %q", resp.Model)
	}
	if resp.Content != "PROBLEM: Missing package" {
		t.Fatalf("unexpected content: %q", resp.Content)
	}
}
