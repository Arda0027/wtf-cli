package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := Default()
	if cfg.Provider != "auto" {
		t.Fatalf("expected provider auto, got %q", cfg.Provider)
	}
	if cfg.OllamaURL != "http://localhost:11434" {
		t.Fatalf("expected default OllamaURL, got %q", cfg.OllamaURL)
	}
	if cfg.Language != "en" {
		t.Fatalf("expected default language en, got %q", cfg.Language)
	}
	if cfg.HistoryEnabled {
		t.Fatal("expected history disabled by default")
	}
	if cfg.MaxInputBytes != 65536 {
		t.Fatalf("expected 65536 MaxInputBytes, got %d", cfg.MaxInputBytes)
	}
}

func TestSaveLoadAndEnvOverrides(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("WTF_CONFIG_DIR", tmp)
	t.Setenv("AI_API_KEY", "")
	t.Setenv("AI_BASE_URL", "")
	t.Setenv("AI_MODEL", "")
	t.Setenv("WTF_OLLAMA_URL", "")
	t.Setenv("OLLAMA_HOST", "")

	cfg := Default()
	if err := cfg.Set("language", "tr"); err != nil {
		t.Fatalf("Set language failed: %v", err)
	}
	if err := cfg.Set("history_enabled", "true"); err != nil {
		t.Fatalf("Set history_enabled failed: %v", err)
	}
	if err := cfg.Set("cloud_api_key", "sk_live_1234567890abcdef"); err != nil {
		t.Fatalf("Set cloud_api_key failed: %v", err)
	}

	if err := Save(cfg); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	if _, err := os.Stat(filepath.Join(tmp, "config.json")); err != nil {
		t.Fatalf("expected config.json to exist: %v", err)
	}

	t.Setenv("AI_MODEL", "qwen2.5-coder:7b")
	t.Setenv("AI_BASE_URL", "https://example.com/v1/")
	loaded, err := Load()
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if loaded.Language != "tr" {
		t.Fatalf("expected language tr, got %q", loaded.Language)
	}
	if !loaded.HistoryEnabled {
		t.Fatal("expected history_enabled true")
	}
	if loaded.Model != "qwen2.5-coder:7b" {
		t.Fatalf("expected env override AI_MODEL, got %q", loaded.Model)
	}
	if loaded.CloudBaseURL != "https://example.com/v1" {
		t.Fatalf("expected trimmed AI_BASE_URL, got %q", loaded.CloudBaseURL)
	}

	// Ensure secret is masked on Get and RedactedCopy
	gotKey, err := loaded.Get("cloud_api_key")
	if err != nil {
		t.Fatalf("Get cloud_api_key failed: %v", err)
	}
	if strings.Contains(gotKey, "1234567890") {
		t.Fatalf("secret leaked in Get: %q", gotKey)
	}
	redacted := loaded.RedactedCopy()
	if strings.Contains(redacted.CloudAPIKey, "1234567890") {
		t.Fatalf("secret leaked in RedactedCopy: %q", redacted.CloudAPIKey)
	}
}

func TestValidationErrors(t *testing.T) {
	cfg := Default()
	cases := []struct {
		key string
		val string
	}{
		{"provider", "invalid"},
		{"ollama_url", "ftp://localhost:11434"},
		{"language", "zz"},
		{"max_input_bytes", "10"},
		{"request_timeout_sec", "1"},
		{"unknown_key", "1"},
	}
	for _, tc := range cases {
		if err := cfg.Set(tc.key, tc.val); err == nil {
			t.Errorf("expected error for Set(%q, %q)", tc.key, tc.val)
		}
	}
}
