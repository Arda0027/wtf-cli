package analyzer

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/wtf-cli/wtf-cli/internal/security"
)

// Category identifies the high-level class of failure.
type Category string

const (
	CategoryStackTrace  Category = "stack_trace"
	CategoryGitConflict Category = "git"
	CategoryDependency  Category = "dependency"
	CategoryDocker      Category = "docker"
	CategoryKubernetes  Category = "kubernetes"
	CategoryTestFailure Category = "test_failure"
	CategoryNetwork     Category = "network"
	CategoryEnvironment Category = "environment"
	CategoryDatabase    Category = "database"
	CategoryShell       Category = "shell"
	CategoryUnknown     Category = "unknown"
)

// Step represents a concrete repair or diagnostic step with safety and verification metadata.
type Step struct {
	Title       string
	Command     string
	Explanation string
	VerifyCmd   string
	RollbackCmd string
	Risk        security.RiskLevel
}

// Diagnosis is the result of deterministic classification before (or without) AI.
type Diagnosis struct {
	Matched      bool
	RuleID       string
	Category     Category
	Ecosystem    string
	Problem      string
	RootCause    string
	Explanation  string
	Solution     string
	Command      string
	Alternatives []string
	Steps        []Step
	VerifyCmd    string
	Confidence   string
	Assumptions  string
	Entities     map[string]string
	FailedTests  []string
}

var (
	reFileLine   = regexp.MustCompile(`([A-Za-z0-9_./\\-]+\.(?:go|py|js|ts|tsx|jsx|rs|java|rb|php|sh|ps1|yaml|yml|json|sql)):(\d+)`)
	rePort       = regexp.MustCompile(`(?i)(?:port\s+|:)(\d{2,5})\b`)
	reExitCode   = regexp.MustCompile(`(?i)exit\s+(?:code|status)\s+(\d+)`)
	reGoFailTest = regexp.MustCompile(`--- FAIL:\s+([A-Za-z0-9_/.]+)`)
	rePyFailTest = regexp.MustCompile(`FAILED\s+([^\s]+::[^\s]+)`)
	reJSFailFile = regexp.MustCompile(`(?m)^FAIL\s+([^\s]+)`)
)

// Analyze runs deterministic error classification and entity extraction on sanitized input.
func Analyze(input string) Diagnosis {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return Diagnosis{Category: CategoryUnknown, Ecosystem: "generic", Confidence: "Low (empty input)"}
	}

	entities := extractEntities(trimmed)
	failedTests := extractFailedTests(trimmed)

	for _, r := range deterministicRules {
		if r.match(trimmed) {
			d := r.build(trimmed, entities, failedTests)
			d.Matched = true
			d.RuleID = r.id
			if d.Entities == nil {
				d.Entities = entities
			}
			if len(d.FailedTests) == 0 && len(failedTests) > 0 {
				d.FailedTests = failedTests
			}
			if len(d.Steps) == 0 && d.Command != "" {
				a := security.EvaluateCommand(d.Command)
				d.Steps = []Step{{
					Title:       "Apply primary fix",
					Command:     d.Command,
					Explanation: d.Solution,
					VerifyCmd:   d.VerifyCmd,
					Risk:        a.Risk,
				}}
			}
			return d
		}
	}

	// Fallback if test failure patterns were found without a more specific rule
	if len(failedTests) > 0 {
		return Diagnosis{
			Matched:     true,
			RuleID:      "generic-test-failure",
			Category:    CategoryTestFailure,
			Ecosystem:   detectEcosystemHint(trimmed),
			Problem:     fmt.Sprintf("%d test(s) failed: %s", len(failedTests), strings.Join(limitSlice(failedTests, 5), ", ")),
			RootCause:   "One or more assertions, fixtures, or test preconditions failed during the test run.",
			Explanation: "Inspect the failing assertion output and file locations to verify whether implementation code or test expectations drifted.",
			Solution:    "Re-run only the failing tests with verbose output to isolate the root cause.",
			Alternatives: []string{
				"Compare recent changes with `git diff` to see what broke the failing tests.",
				"Check test environment variables and mock/fixture dependencies.",
			},
			Confidence:  "Medium (80%)",
			Entities:    entities,
			FailedTests: failedTests,
		}
	}

	return Diagnosis{
		Matched:     false,
		Category:    CategoryUnknown,
		Ecosystem:   detectEcosystemHint(trimmed),
		Confidence:  "Low (requires AI or additional context)",
		Entities:    entities,
		FailedTests: failedTests,
	}
}

// FormatPreAnalysis produces a compact text summary for enriching AI prompts.
func FormatPreAnalysis(d Diagnosis) string {
	if !d.Matched && len(d.Entities) == 0 && len(d.FailedTests) == 0 {
		return ""
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Category: %s | Ecosystem: %s | MatchedRule: %s\n", d.Category, d.Ecosystem, d.RuleID)
	if d.Problem != "" {
		sb.WriteString("Preliminary Problem: " + d.Problem + "\n")
	}
	if d.RootCause != "" {
		sb.WriteString("Preliminary Cause: " + d.RootCause + "\n")
	}
	if len(d.FailedTests) > 0 {
		sb.WriteString("Failing Tests: " + strings.Join(limitSlice(d.FailedTests, 8), ", ") + "\n")
	}
	for k, v := range d.Entities {
		fmt.Fprintf(&sb, "Entity[%s]: %s\n", k, v)
	}
	return strings.TrimSpace(sb.String())
}

func extractEntities(s string) map[string]string {
	out := make(map[string]string)
	if m := reFileLine.FindStringSubmatch(s); len(m) == 3 {
		out["location"] = m[1] + ":" + m[2]
	}
	if m := rePort.FindStringSubmatch(s); len(m) == 2 {
		out["port"] = m[1]
	}
	if m := reExitCode.FindStringSubmatch(s); len(m) == 2 {
		out["exit_code"] = m[1]
	}
	return out
}

func extractFailedTests(s string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, m := range reGoFailTest.FindAllStringSubmatch(s, -1) {
		if len(m) >= 2 {
			add(m[1])
		}
	}
	for _, m := range rePyFailTest.FindAllStringSubmatch(s, -1) {
		if len(m) >= 2 {
			add(m[1])
		}
	}
	for _, m := range reJSFailFile.FindAllStringSubmatch(s, -1) {
		if len(m) >= 2 {
			add(m[1])
		}
	}
	return out
}

func detectEcosystemHint(s string) string {
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "pnpm") || strings.Contains(lower, "npm err!") || strings.Contains(lower, "node:") || strings.Contains(lower, "node_modules"):
		return "node/npm"
	case strings.Contains(lower, "traceback") || strings.Contains(lower, "pip ") || strings.Contains(lower, "pytest") || strings.Contains(lower, ".py\""):
		return "python"
	case strings.Contains(lower, "go.mod") || strings.Contains(lower, "goroutine ") || strings.Contains(lower, "go: "):
		return "go"
	case strings.Contains(lower, "docker") || strings.Contains(lower, "dockerfile"):
		return "docker"
	case strings.Contains(lower, "kubectl") || strings.Contains(lower, "crashloopbackoff") || strings.Contains(lower, "imagepullbackoff"):
		return "kubernetes"
	case strings.Contains(lower, "git ") || strings.Contains(lower, "merge conflict") || strings.Contains(lower, "fatal: "):
		return "git"
	case strings.Contains(lower, "postgres") || strings.Contains(lower, "mysql") || strings.Contains(lower, "sqlite") || strings.Contains(lower, "sqlstate"):
		return "sql"
	case strings.Contains(lower, "powershell") || strings.Contains(lower, "cmdlet"):
		return "powershell"
	default:
		return "shell"
	}
}

func limitSlice(items []string, max int) []string {
	if len(items) <= max {
		return items
	}
	return items[:max]
}
