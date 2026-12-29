package cloud

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/wtf-cli/wtf-cli/internal/ai"
)

func TestCloudGenerateMocked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-secret-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "gpt-4o-mini",
			"choices": []map[string]any{
				{
					"message": map[string]string{
						"role":    "assistant",
						"content": "PROBLEM: Port already in use",
					},
				},
			},
		})
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "test-secret-key", 5*time.Second)
	resp, err := c.Generate(context.Background(), ai.Request{
		SystemPrompt: "System",
		UserPrompt:   "User",
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if resp.Content != "PROBLEM: Port already in use" {
		t.Fatalf("unexpected content: %q", resp.Content)
	}
}

func TestCloudMissingKey(t *testing.T) {
	c := NewClient("https://example.com/v1", "", 5*time.Second)
	_, err := c.Generate(context.Background(), ai.Request{UserPrompt: "hi"})
	if err == nil || strings.Contains(err.Error(), "Bearer") {
		t.Fatalf("expected clean missing key error, got: %v", err)
	}
}
