package privacy

import (
	"path/filepath"
	"regexp"
	"strings"
)

// RedactedPlaceholder is used to replace detected secrets.
const RedactedPlaceholder = "[REDACTED_SECRET]"

// Result holds the sanitized text and metadata about what was redacted.
type Result struct {
	Sanitized     string
	RedactedCount int
	Categories    []string
}

type rule struct {
	category string
	re       *regexp.Regexp
	repl     string // if empty, replace entire match with RedactedPlaceholder
}

var rules = []rule{
	{
		category: "private_key",
		re:       regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`),
		repl:     "[REDACTED_PRIVATE_KEY]",
	},
	{
		category: "stripe_key",
		re:       regexp.MustCompile(`\b(?:sk|pk|rk)_(?:live|test)_[A-Za-z0-9]{6,}\b`),
	},
	{
		category: "github_token",
		re:       regexp.MustCompile(`\b(?:ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{16,}\b|\bgithub_pat_[A-Za-z0-9_]{20,}\b`),
	},
	{
		category: "gitlab_token",
		re:       regexp.MustCompile(`\bglpat-[A-Za-z0-9\-_]{16,}\b`),
	},
	{
		category: "aws_access_key",
		re:       regexp.MustCompile(`\b(?:AKIA|ASIA|AROA|AIDA)[0-9A-Z]{16}\b`),
	},
	{
		category: "google_api_key",
		re:       regexp.MustCompile(`\bAIza[0-9A-Za-z\-_]{25,}\b`),
	},
	{
		category: "slack_token",
		re:       regexp.MustCompile(`\bxox[baprs]-[0-9A-Za-z\-]{10,}\b`),
	},
	{
		category: "npm_token",
		re:       regexp.MustCompile(`\bnpm_[A-Za-z0-9]{20,}\b`),
	},
	{
		category: "pypi_token",
		re:       regexp.MustCompile(`\bpypi-[A-Za-z0-9\-_]{20,}\b`),
	},
	{
		category: "sendgrid_key",
		re:       regexp.MustCompile(`\bSG\.[A-Za-z0-9\-_]{16,}\.[A-Za-z0-9\-_]{16,}\b`),
	},
	{
		category: "openai_key",
		re:       regexp.MustCompile(`\bsk-(?:proj-|ant-|svcacct-)?[A-Za-z0-9\-_]{16,}\b`),
	},
	{
		category: "jwt",
		re:       regexp.MustCompile(`\beyJ[A-Za-z0-9\-_]{10,}\.eyJ[A-Za-z0-9\-_]{10,}\.[A-Za-z0-9\-_]{10,}\b`),
	},
	{
		category: "auth_header",
		re:       regexp.MustCompile(`(?i)(Authorization\s*:\s*(?:Bearer|Basic|Token)\s+)[^\s"']+`),
		repl:     "${1}" + RedactedPlaceholder,
	},
	{
		category: "url_credentials",
		re:       regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^:\s/@]+:)([^@\s/]+)(@)`),
		repl:     "${1}" + RedactedPlaceholder + "${3}",
	},
	{
		category: "connection_string_secret",
		re:       regexp.MustCompile(`(?i)((?:AccountKey|SharedAccessKey|Password|Pwd)\s*=\s*)([^;\r\n"']+)`),
		repl:     "${1}" + RedactedPlaceholder,
	},
	{
		category: "secret_assignment",
		re:       regexp.MustCompile(`(?i)(\b(?:[a-z0-9_]*_)?(?:api_?key|apikey|secret|client_secret|access_token|refresh_token|auth_token|session_token|token|password|passwd|pwd|private_key|db_pass|aws_secret_access_key|signing_key)\b\s*[:=]\s*)(?:"([^"\r\n]+)"|'([^'\r\n]+)'|([^\s,;'"\r\n]+))`),
		repl:     "${1}" + RedactedPlaceholder,
	},
	{
		category: "cli_secret_flag",
		re:       regexp.MustCompile(`(?i)(--(?:password|token|api-key|apikey|secret|auth-token|client-secret)(?:=|\s+))(?:"[^"\r\n]+"|'[^'\r\n]+'|[^\s"']+)`),
		repl:     "${1}" + RedactedPlaceholder,
	},
}

var sensitiveFilePatterns = []string{
	".env",
	".env.*",
	"*.pem",
	"*.key",
	"*.p12",
	"*.pfx",
	"*.jks",
	"*.kdbx",
	"id_rsa",
	"id_dsa",
	"id_ecdsa",
	"id_ed25519",
	"credentials.json",
	"service-account*.json",
	"secrets.yaml",
	"secrets.yml",
	".npmrc",
	".pypirc",
	".netrc",
	".dockercfg",
	"kubeconfig",
	"terraform.tfstate*",
	"*.tfvars",
}

// Sanitize scans input text for secrets, tokens, passwords, and private keys,
// replacing them with safe placeholders.
func Sanitize(input string) Result {
	if input == "" {
		return Result{}
	}

	out := input
	total := 0
	seen := make(map[string]bool)
	var cats []string

	for _, r := range rules {
		matches := r.re.FindAllStringIndex(out, -1)
		if len(matches) == 0 {
			continue
		}
		if r.repl != "" {
			out = r.re.ReplaceAllString(out, r.repl)
		} else {
			out = r.re.ReplaceAllString(out, RedactedPlaceholder)
		}
		total += len(matches)
		if !seen[r.category] {
			seen[r.category] = true
			cats = append(cats, r.category)
		}
	}

	return Result{
		Sanitized:     out,
		RedactedCount: total,
		Categories:    cats,
	}
}

// ContainsSecret reports whether Sanitize would redact anything in input.
func ContainsSecret(input string) bool {
	if strings.TrimSpace(input) == "" {
		return false
	}
	for _, r := range rules {
		if r.re.MatchString(input) {
			return true
		}
	}
	return false
}

// IsSensitiveFile reports whether a file path matches a sensitive file pattern
// that should be excluded from automatic project inspection.
func IsSensitiveFile(path string) bool {
	clean := filepath.ToSlash(strings.TrimSpace(path))
	if clean == "" {
		return false
	}
	base := strings.ToLower(filepath.Base(clean))
	lower := strings.ToLower(clean)

	if strings.Contains(lower, "/.ssh/") || strings.HasPrefix(lower, ".ssh/") ||
		strings.Contains(lower, "/.aws/") || strings.HasPrefix(lower, ".aws/") ||
		strings.Contains(lower, "/.gnupg/") || strings.HasPrefix(lower, ".gnupg/") {
		return true
	}

	if base == ".env" || strings.HasPrefix(base, ".env.") {
		// Allow explicitly harmless templates like .env.example / .env.sample / .env.template
		if base == ".env.example" || base == ".env.sample" || base == ".env.template" {
			return false
		}
		return true
	}

	for _, pat := range sensitiveFilePatterns {
		if matched, err := filepath.Match(pat, base); err == nil && matched {
			return true
		}
	}
	return false
}

// CloudDisclosure describes the exact sanitized payload that would be transmitted
// to a cloud provider so the user can review and approve it first.
type CloudDisclosure struct {
	Endpoint       string
	Model          string
	RedactedCount  int
	Categories     []string
	PayloadPreview string
}

// BuildCloudDisclosure prepares a transparent summary of sanitized content
// before transmitting to a remote OpenAI-compatible API.
func BuildCloudDisclosure(endpoint, model string, sanitized Result, maxPreview int) CloudDisclosure {
	if maxPreview <= 0 {
		maxPreview = 500
	}
	preview := sanitized.Sanitized
	if len(preview) > maxPreview {
		preview = preview[:maxPreview] + "\n... [truncated preview]"
	}
	return CloudDisclosure{
		Endpoint:       endpoint,
		Model:          model,
		RedactedCount:  sanitized.RedactedCount,
		Categories:     append([]string(nil), sanitized.Categories...),
		PayloadPreview: preview,
	}
}
