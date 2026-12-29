package history

import (
	"strings"
	"testing"

	"github.com/wtf-cli/wtf-cli/internal/config"
)

func TestHistoryDisabledByDefault(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("WTF_CONFIG_DIR", tmp)

	cfg := config.Default()
	if err := Record(cfg, Entry{Problem: "test"}); err != nil {
		t.Fatalf("Record failed: %v", err)
	}
	list, err := LoadAll()
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("expected 0 entries when disabled, got %d", len(list))
	}
}

func TestHistoryOptInSanitizesAndClears(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("WTF_CONFIG_DIR", tmp)

	cfg := config.Default()
	cfg.HistoryEnabled = true

	if err := Record(cfg, Entry{
		Command:  "explain",
		Problem:  "auth failed for sk_live_9876543210",
		Solution: "rotate key",
		Risk:     "Low",
	}); err != nil {
		t.Fatalf("Record failed: %v", err)
	}

	list, err := LoadAll()
	if err != nil {
		t.Fatalf("LoadAll failed: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(list))
	}
	if strings.Contains(list[0].Problem, "sk_live_9876543210") {
		t.Fatalf("secret leaked in stored history: %q", list[0].Problem)
	}

	if err := Clear(); err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	list, _ = LoadAll()
	if len(list) != 0 {
		t.Fatalf("expected 0 entries after Clear, got %d", len(list))
	}
}
