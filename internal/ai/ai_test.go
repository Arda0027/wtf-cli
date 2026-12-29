package ai

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestBuildAndParseStructuredReport(t *testing.T) {
	sys, usr := BuildDiagnosticPrompts("fix", "Turkish", "Category: go", "undefined: fmt.PrintLn", "Languages: Go")
	if !strings.Contains(sys, "Turkish") {
		t.Fatalf("expected target language in system prompt: %s", sys)
	}
	if !strings.Contains(usr, "MODE: FIX") || !strings.Contains(usr, "DETERMINISTIC PRE-ANALYSIS") {
		t.Fatalf("unexpected user prompt: %s", usr)
	}

	raw := `**PROBLEM:** Typo in Go standard library function name.
**ROOT CAUSE:** fmt.PrintLn does not exist; Go uses fmt.Println.
**EXPLANATION:** Go identifiers are case-sensitive.
**SUGGESTED SOLUTION:** Replace PrintLn with Println.
**COMMAND:**
` + "```sh\ngofmt -w .\n```" + `
**ALTERNATIVE SOLUTIONS:**
- Edit the call site directly
- Run go vet ./...
**RISK LEVEL:** Low
**CONFIDENCE:** High (98%)
**ASSUMPTIONS:** None`

	parsed := ParseStructuredReport(raw)
	if parsed.Problem == "" || parsed.Cause == "" || parsed.Explanation == "" {
		t.Fatalf("expected parsed fields, got %+v", parsed)
	}
	if parsed.Command != "gofmt -w ." {
		t.Fatalf("expected code-fence stripped command, got %q", parsed.Command)
	}
	if len(parsed.Alternatives) != 2 {
		t.Fatalf("expected 2 alternatives, got %v", parsed.Alternatives)
	}
	if parsed.Risk != "Low" {
		t.Fatalf("expected Low risk, got %q", parsed.Risk)
	}
	if parsed.Assumptions != "" {
		t.Fatalf("expected empty assumptions for None, got %q", parsed.Assumptions)
	}
}

func TestRetryHelpers(t *testing.T) {
	if !IsRetryableStatus(http.StatusTooManyRequests) || !IsRetryableStatus(http.StatusServiceUnavailable) {
		t.Fatal("expected 429 and 503 to be retryable")
	}
	if IsRetryableStatus(http.StatusUnauthorized) || IsRetryableStatus(http.StatusBadRequest) {
		t.Fatal("expected 401 and 400 not to be retryable")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := RetrySleep(ctx, 2*time.Second); err == nil {
		t.Fatal("expected cancelled context error")
	}
}
