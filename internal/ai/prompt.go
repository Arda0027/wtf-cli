package ai

import (
	"fmt"
	"strings"
)

// StructuredReport represents parsed sections returned by an AI completion.
type StructuredReport struct {
	Problem      string
	Cause        string
	Explanation  string
	Solution     string
	Command      string
	Alternatives []string
	Risk         string
	Confidence   string
	Assumptions  string
}

// BuildDiagnosticPrompts creates deterministic system and user prompts tailored to the output language
// and mode ("explain", "fix", "why", "debug", "ask", "review").
func BuildDiagnosticPrompts(mode, langName, preAnalysis, sanitizedInput, projectCtx string) (string, string) {
	if langName == "" {
		langName = "English"
	}

	system := fmt.Sprintf(`You are WTF-CLI, a precise, security-conscious terminal diagnostic copilot.
Respond strictly in %s.
Do NOT invent facts, file paths, or command flags you cannot infer from the input.
Never propose destructive commands without noting their risk.
Format your response cleanly with these exact uppercase section labels (one section per header):

PROBLEM: <1-2 sentence summary of what failed>
CAUSE: <concise root cause>
EXPLANATION: <clear developer-friendly explanation of why it broke>
SOLUTION: <actionable fix guidance>
COMMAND: <single safest copyable shell command, or NONE if no command is appropriate>
ALTERNATIVES:
- <alternative 1>
- <alternative 2>
RISK: <Low|Medium|High>
CONFIDENCE: <High|Medium|Low with brief percentage or reason>
ASSUMPTIONS: <any missing context or assumptions; write None if fully clear>`, langName)

	var user strings.Builder
	user.WriteString("MODE: " + strings.ToUpper(strings.TrimSpace(mode)) + "\n")
	if preAnalysis != "" {
		user.WriteString("\nDETERMINISTIC PRE-ANALYSIS:\n" + preAnalysis + "\n")
	}
	if projectCtx != "" {
		user.WriteString("\nPROJECT CONTEXT (SANITIZED):\n" + projectCtx + "\n")
	}
	user.WriteString("\nTERMINAL INPUT (SANITIZED):\n" + sanitizedInput)

	return system, user.String()
}

// ParseStructuredReport extracts structured sections from an AI response while gracefully
// tolerating minor formatting variations from smaller local models.
func ParseStructuredReport(raw string) StructuredReport {
	var rep StructuredReport
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	current := ""
	var buf []string

	flush := func() {
		val := strings.TrimSpace(strings.Join(buf, "\n"))
		buf = nil
		if val == "" {
			return
		}
		switch current {
		case "PROBLEM":
			rep.Problem = val
		case "CAUSE":
			rep.Cause = val
		case "EXPLANATION":
			rep.Explanation = val
		case "SOLUTION":
			rep.Solution = val
		case "COMMAND":
			cmd := stripCodeFences(val)
			if !strings.EqualFold(cmd, "none") && !strings.EqualFold(cmd, "n/a") {
				rep.Command = cmd
			}
		case "ALTERNATIVES":
			for _, line := range strings.Split(val, "\n") {
				clean := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*•0123456789.) "))
				if clean != "" && !strings.EqualFold(clean, "none") {
					rep.Alternatives = append(rep.Alternatives, clean)
				}
			}
		case "RISK":
			rep.Risk = normalizeRiskString(val)
		case "CONFIDENCE":
			rep.Confidence = val
		case "ASSUMPTIONS":
			if !strings.EqualFold(val, "none") {
				rep.Assumptions = val
			}
		}
	}

	headers := map[string]string{
		"PROBLEM:":                    "PROBLEM",
		"ROOT CAUSE:":                 "CAUSE",
		"CAUSE:":                      "CAUSE",
		"EXPLANATION:":                "EXPLANATION",
		"SUGGESTED SOLUTION:":         "SOLUTION",
		"SOLUTION:":                   "SOLUTION",
		"COMMAND:":                    "COMMAND",
		"ALTERNATIVE SOLUTIONS:":      "ALTERNATIVES",
		"ALTERNATIVES:":               "ALTERNATIVES",
		"RISK LEVEL:":                 "RISK",
		"RISK:":                       "RISK",
		"CONFIDENCE:":                 "CONFIDENCE",
		"ASSUMPTIONS:":                "ASSUMPTIONS",
		"ASSUMPTIONS / MISSING INFO:": "ASSUMPTIONS",
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		upper := strings.ToUpper(trimmed)
		// Strip markdown bolding around headers like **PROBLEM:**
		upperClean := strings.TrimPrefix(upper, "**")
		upperClean = strings.ReplaceAll(upperClean, ":**", ":")
		upperClean = strings.ReplaceAll(upperClean, "**", "")

		matchedHeader := ""
		rest := ""
		for prefix, key := range headers {
			if strings.HasPrefix(upperClean, prefix) {
				matchedHeader = key
				// Extract remainder from original trimmed line after the colon
				if idx := strings.Index(trimmed, ":"); idx >= 0 {
					rest = strings.TrimSpace(strings.TrimPrefix(trimmed[idx+1:], "**"))
				}
				break
			}
		}

		if matchedHeader != "" {
			flush()
			current = matchedHeader
			if rest != "" {
				buf = append(buf, rest)
			}
			continue
		}
		if current != "" {
			buf = append(buf, line)
		} else if trimmed != "" {
			// Fallback text before any recognized header
			buf = append(buf, line)
		}
	}
	if current == "" && len(buf) > 0 {
		rep.Explanation = strings.TrimSpace(strings.Join(buf, "\n"))
	} else {
		flush()
	}

	return rep
}

func stripCodeFences(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		lines := strings.Split(s, "\n")
		if len(lines) >= 2 {
			lines = lines[1:]
		}
		if len(lines) > 0 && strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), "```") {
			lines = lines[:len(lines)-1]
		}
		s = strings.TrimSpace(strings.Join(lines, "\n"))
	}
	s = strings.Trim(s, "`")
	return strings.TrimSpace(s)
}

func normalizeRiskString(s string) string {
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "high"):
		return "High"
	case strings.Contains(lower, "medium"):
		return "Medium"
	default:
		return "Low"
	}
}
