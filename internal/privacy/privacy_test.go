package privacy

import (
	"strings"
	"testing"
)

func TestSanitizeSecrets(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		leaked   string
		expected string
	}{
		{
			name:     "stripe live key",
			input:    "Error: invalid key sk_live_123456789",
			leaked:   "sk_live_123456789",
			expected: "[REDACTED_SECRET]",
		},
		{
			name:     "github pat",
			input:    "remote: invalid token ghp_1234567890abcdef1234567890abcdef1234",
			leaked:   "ghp_1234567890",
			expected: "[REDACTED_SECRET]",
		},
		{
			name:     "openai key",
			input:    "OPENAI_API_KEY=sk-proj-abcdef1234567890abcdef123456",
			leaked:   "abcdef1234567890",
			expected: "[REDACTED_SECRET]",
		},
		{
			name:     "password assignment",
			input:    `db_config: password="SuperSecretPassword123!"`,
			leaked:   "SuperSecretPassword123",
			expected: "[REDACTED_SECRET]",
		},
		{
			name:     "url credentials",
			input:    "dial tcp: postgres://admin:MySecretPass99@db.internal:5432/app",
			leaked:   "MySecretPass99",
			expected: "postgres://admin:[REDACTED_SECRET]@db.internal:5432/app",
		},
		{
			name:     "bearer header",
			input:    "Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abc123def456",
			leaked:   "eyJhbGciOiJIUzI1NiJ9",
			expected: "Authorization: Bearer [REDACTED_SECRET]",
		},
		{
			name:     "private key block",
			input:    "-----BEGIN RSA PRIVATE KEY-----\nMIIEpAIBAAKCAQEA\n-----END RSA PRIVATE KEY-----",
			leaked:   "MIIEpAIBAAKCAQEA",
			expected: "[REDACTED_PRIVATE_KEY]",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := Sanitize(tc.input)
			if strings.Contains(res.Sanitized, tc.leaked) {
				t.Fatalf("secret %q leaked in %q", tc.leaked, res.Sanitized)
			}
			if !strings.Contains(res.Sanitized, tc.expected) {
				t.Fatalf("expected %q in %q", tc.expected, res.Sanitized)
			}
			if res.RedactedCount == 0 {
				t.Fatal("expected RedactedCount > 0")
			}
		})
	}
}

func TestSanitizeCleanInput(t *testing.T) {
	input := "go build: undefined: fmt.PrintLn"
	res := Sanitize(input)
	if res.RedactedCount != 0 {
		t.Fatalf("expected 0 redactions, got %d", res.RedactedCount)
	}
	if res.Sanitized != input {
		t.Fatalf("expected unchanged output, got %q", res.Sanitized)
	}
}
