package project

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestInspectRespectsGitignoreAndSensitiveFiles(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, ".gitignore"), []byte("ignored_dir/\n*.log\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/app\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, "main.go"), []byte("package main\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, ".env"), []byte("SECRET=123\n"), 0o600)
	_ = os.WriteFile(filepath.Join(tmp, ".env.example"), []byte("SECRET=changeme\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(tmp, "ignored_dir"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "ignored_dir", "package.json"), []byte(`{"name":"ignored"}`), 0o644)

	ctx := Inspect(context.Background(), tmp)
	if len(ctx.Languages) != 1 || ctx.Languages[0] != "Go" {
		t.Fatalf("expected only Go (ignored_dir should be skipped), got %v", ctx.Languages)
	}
	if len(ctx.SensitiveFiles) != 1 || ctx.SensitiveFiles[0] != ".env" {
		t.Fatalf("expected .env flagged in SensitiveFiles and .env.example allowed, got %v", ctx.SensitiveFiles)
	}
}
