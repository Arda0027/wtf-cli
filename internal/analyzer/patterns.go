package analyzer

import "strings"

// Match describes a detected error pattern from a specific ecosystem.
type Match struct {
	Ecosystem  string
	Category   string
	Summary    string
	Suggestion string
	Command    string
}

// DetectPatterns inspects terminal output using the deterministic rule engine.
func DetectPatterns(text string) []Match {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	d := Analyze(text)
	if !d.Matched {
		return nil
	}
	return []Match{
		{
			Ecosystem:  d.Ecosystem,
			Category:   string(d.Category),
			Summary:    d.Problem,
			Suggestion: d.Solution,
			Command:    d.Command,
		},
	}
}
