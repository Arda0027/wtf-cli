package cli

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wtf-cli/wtf-cli/internal/config"
)

func TestPipeModeEndToEndWithMockOllama(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": []map[string]string{{"name": "qwen2.5-coder:7b"}},
			})
		case "/api/chat":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"model": "qwen2.5-coder:7b",
				"message": map[string]string{
					"role": "assistant",
					"content": `PROBLEM:
Undefined symbol in Go build.

CAUSE:
Typo in fmt.Println.

EXPLANATION:
Go identifiers are case-sensitive.

SOLUTION:
Fix the capitalization to fmt.Println.

COMMAND:
go build ./...

RISK:
Low

CONFIDENCE:
High`,
				},
			})
		}
	}))
	defer srv.Close()

	tmp := t.TempDir()
	t.Setenv("WTF_CONFIG_DIR", tmp)
	t.Setenv("WTF_OLLAMA_URL", srv.URL)
	t.Setenv("NO_COLOR", "1")

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.WriteString("main.go:5:2: undefined: fmt.PrintLn with sk_live_123456789\n")
	_ = w.Close()

	oldStdin := os.Stdin
	oldStdout := os.Stdout
	os.Stdin = r

	outR, outW, _ := os.Pipe()
	os.Stdout = outW

	defer func() {
		os.Stdin = oldStdin
		os.Stdout = oldStdout
	}()

	exportPath := filepath.Join(tmp, "report.md")
	cmd := NewRootCmd(BuildInfo{Version: "1.0.0"})
	cmd.SetArgs([]string{"--export", exportPath})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("root command failed: %v", err)
	}
	_ = outW.Close()

	var buf bytes.Buffer
	_, _ = buf.ReadFrom(outR)
	output := buf.String()

	if !strings.Contains(output, "[WTF-CLI]") {
		t.Fatalf("expected [WTF-CLI] header in output, got:\n%s", output)
	}
	if !strings.Contains(output, "Undefined symbol in Go build.") {
		t.Fatalf("expected parsed problem in output, got:\n%s", output)
	}
	if strings.Contains(output, "sk_live_123456789") {
		t.Fatalf("secret leaked in output:\n%s", output)
	}

	mdBytes, err := os.ReadFile(exportPath)
	if err != nil || !strings.Contains(string(mdBytes), "Undefined symbol in Go build.") {
		t.Fatalf("expected exported markdown report, err=%v", err)
	}
}

func TestSubcommandsOfflineAndLocalOnly(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("WTF_CONFIG_DIR", tmp)
	t.Setenv("WTF_OLLAMA_URL", "http://127.0.0.1:1")
	t.Setenv("NO_COLOR", "1")

	// 1. Offline deterministic explain + fix non-interactive
	for _, args := range [][]string{
		{"explain", "--offline", "npm ERR! code ERESOLVE unable to resolve dependency tree"},
		{"why", "--offline", "CONFLICT (content): Merge conflict in main.go"},
		{"fix", "--offline", "--non-interactive", "ModuleNotFoundError: No module named 'flask'"},
		{"debug", "--offline", "--non-interactive", "Bind for 0.0.0.0:8080 failed: port is already allocated"},
		{"demo", "docker"},
		{"doctor", "--env", "--json"},
		{"history", "enable"},
		{"history", "stats"},
		{"config", "set", "language", "en"},
		{"version"},
	} {
		cmd := NewRootCmd(BuildInfo{Version: "1.0.0"})
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("command %v failed: %v", args, err)
		}
	}

	// 2. Local-only blocks cloud even when AI_API_KEY is set and input has no deterministic match
	t.Setenv("AI_API_KEY", "sk-test-1234567890abcdef")
	cmd := NewRootCmd(BuildInfo{Version: "1.0.0"})
	cmd.SetArgs([]string{"ask", "--local", "--provider", "cloud", "completely unknown cryptic prompt"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "local_only") {
		t.Fatalf("expected local_only error blocking cloud, got: %v", err)
	}

	_ = config.Default()
}
