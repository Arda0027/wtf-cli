package projctx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsSensitivePath(t *testing.T) {
	if !IsSensitivePath(".env") || !IsSensitivePath(".env.production") || !IsSensitivePath("server.key") {
		t.Fatal("expected sensitive paths to be detected")
	}
	if IsSensitivePath("go.mod") || IsSensitivePath("README.md") {
		t.Fatal("did not expect non-sensitive paths to be flagged")
	}
}

func TestInspectGoProject(t *testing.T) {
	tmp := t.TempDir()
	_ = os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module example.com/test\n"), 0o644)

	info := Inspect(tmp)
	if len(info.Languages) == 0 || info.Languages[0] != "Go" {
		t.Fatalf("expected Go language, got %v", info.Languages)
	}
	if info.PackageManager != "go modules" {
		t.Fatalf("expected go modules, got %q", info.PackageManager)
	}
}
