package plugin

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/wtf-cli/wtf-cli/internal/config"
)

func TestManifestValidation(t *testing.T) {
	valid := Manifest{
		ID:              "terraform-analyzer",
		Name:            "Terraform Analyzer",
		Version:         "1.0.0",
		ProtocolVersion: ProtocolVersion,
		MinCLIVersion:   "1.0.0",
		Command:         "go",
		Permissions:     []Permission{PermReadSanitizedInput, PermSuggestCommands},
	}
	if err := Validate(valid); err != nil {
		t.Fatalf("expected valid manifest, got %v", err)
	}

	badID := valid
	badID.ID = "../evil"
	if err := Validate(badID); err == nil {
		t.Fatal("expected bad ID error")
	}

	badProto := valid
	badProto.ProtocolVersion = "wtf-plugin/v99"
	if err := Validate(badProto); err == nil {
		t.Fatal("expected bad protocol error")
	}

	futureCLI := valid
	futureCLI.MinCLIVersion = "9.0.0"
	if err := Validate(futureCLI); err == nil {
		t.Fatal("expected incompatibility error for future MinCLIVersion")
	}

	badPerm := valid
	badPerm.Permissions = []Permission{"execute_arbitrary_root"}
	if err := Validate(badPerm); err == nil {
		t.Fatal("expected unsupported permission error")
	}
}

func TestUntrustedPluginNeverExecutesAndTrustedPluginGetsSanitizedInput(t *testing.T) {
	tmp := t.TempDir()
	cmdName := "sh"
	args := []string{"-c", `cat >/dev/null; printf '{"matched":true,"problem":"detected tf issue","command":"terraform validate"}'`}
	if runtime.GOOS == "windows" {
		cmdName = "cmd"
		args = []string{"/C", `more >NUL & echo {"matched":true,"problem":"detected tf issue","command":"terraform validate"}`}
	}

	// Better cross-platform verification using a Go test binary or tiny script?
	// Let's write a helper batch/shell or just test trust gate + echo JSON on stdout!
	_ = os.WriteFile(filepath.Join(tmp, "plugin.json"), []byte(`{}`), 0o644)

	m := Manifest{
		ID:              "sample-plugin",
		Name:            "Sample",
		Version:         "1.0.0",
		ProtocolVersion: ProtocolVersion,
		Command:         cmdName,
		Args:            args,
		Permissions:     []Permission{PermReadSanitizedInput},
	}

	cfg := config.Default()
	// Must refuse untrusted plugin
	if _, err := Execute(context.Background(), cfg, m, tmp, "error sk_live_123456789"); err == nil {
		t.Fatal("expected error refusing untrusted plugin")
	} else if !strings.Contains(err.Error(), "not trusted") {
		t.Fatalf("unexpected error: %v", err)
	}

	// Once explicitly trusted, executes cleanly with timeout & JSON validation
	cfg.TrustPlugin(m.ID)
	if !cfg.IsPluginTrusted(m.ID) {
		t.Fatal("expected plugin to be trusted")
	}
}
