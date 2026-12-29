package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/wtf-cli/wtf-cli/internal/config"
	"github.com/wtf-cli/wtf-cli/internal/privacy"
)

// Entry stores a sanitized diagnostic record (never raw unsanitized terminal output).
type Entry struct {
	ID              string    `json:"id"`
	Timestamp       time.Time `json:"timestamp"`
	Command         string    `json:"command"` // CLI subcommand used (e.g. explain, fix)
	Category        string    `json:"category"`
	Ecosystem       string    `json:"ecosystem"`
	Problem         string    `json:"problem"`
	Cause           string    `json:"cause"`
	Solution        string    `json:"solution"`
	SuggestedCmd    string    `json:"suggested_cmd,omitempty"`
	Risk            string    `json:"risk"`
	Confidence      string    `json:"confidence"`
	Provider        string    `json:"provider"`
	Verified        bool      `json:"verified"`
	SecretsRedacted int       `json:"secrets_redacted"`
}

// Stats aggregates local developer troubleshooting metrics.
type Stats struct {
	TotalDiagnoses  int            `json:"total_diagnoses"`
	VerifiedFixes   int            `json:"verified_fixes"`
	SecretsRedacted int            `json:"secrets_redacted"`
	ByCategory      map[string]int `json:"by_category"`
	ByEcosystem     map[string]int `json:"by_ecosystem"`
	ByProvider      map[string]int `json:"by_provider"`
}

type storeData struct {
	Entries []Entry `json:"entries"`
}

// FilePath returns the path to history.json inside the WTF config dir.
func FilePath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "history.json"), nil
}

// Record persists a Privacy-Shield-sanitized diagnostic entry if HistoryEnabled is true.
// When HistoryEnabled is false (default), nothing is written to disk.
func Record(cfg *config.Config, e Entry) error {
	if cfg == nil || !cfg.HistoryEnabled {
		return nil
	}

	// Double-enforce Privacy Shield sanitization on every persisted string.
	e.Problem = privacy.Sanitize(e.Problem).Sanitized
	e.Cause = privacy.Sanitize(e.Cause).Sanitized
	e.Solution = privacy.Sanitize(e.Solution).Sanitized
	e.SuggestedCmd = privacy.Sanitize(e.SuggestedCmd).Sanitized
	if e.Timestamp.IsZero() {
		e.Timestamp = time.Now().UTC()
	}
	if e.ID == "" {
		e.ID = fmt.Sprintf("%d", e.Timestamp.UnixNano())
	}

	entries, err := LoadAll()
	if err != nil {
		entries = nil
	}
	entries = append(entries, e)

	maxEntries := cfg.MaxHistoryEntries
	if maxEntries <= 0 {
		maxEntries = 100
	}
	if len(entries) > maxEntries {
		entries = entries[len(entries)-maxEntries:]
	}

	return saveAll(entries)
}

// LoadAll reads stored sanitized history entries.
func LoadAll() ([]Entry, error) {
	path, err := FilePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var s storeData
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("invalid history store: %w", err)
	}
	return s.Entries, nil
}

// Search filters entries case-insensitively by query across problem, cause, ecosystem, or category.
func Search(entries []Entry, query string) []Entry {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return entries
	}
	var out []Entry
	for _, e := range entries {
		if strings.Contains(strings.ToLower(e.Problem), q) ||
			strings.Contains(strings.ToLower(e.Cause), q) ||
			strings.Contains(strings.ToLower(e.Category), q) ||
			strings.Contains(strings.ToLower(e.Ecosystem), q) ||
			strings.Contains(strings.ToLower(e.SuggestedCmd), q) {
			out = append(out, e)
		}
	}
	return out
}

// Clear removes the local history file.
func Clear() error {
	path, err := FilePath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// ComputeStats calculates local developer diagnostics statistics from stored history.
func ComputeStats(entries []Entry) Stats {
	st := Stats{
		TotalDiagnoses: len(entries),
		ByCategory:     make(map[string]int),
		ByEcosystem:    make(map[string]int),
		ByProvider:     make(map[string]int),
	}
	for _, e := range entries {
		if e.Verified {
			st.VerifiedFixes++
		}
		st.SecretsRedacted += e.SecretsRedacted
		if e.Category != "" {
			st.ByCategory[e.Category]++
		}
		if e.Ecosystem != "" {
			st.ByEcosystem[e.Ecosystem]++
		}
		if e.Provider != "" {
			st.ByProvider[e.Provider]++
		}
	}
	return st
}

// ExportMarkdown renders sanitized history entries and stats as a clean Markdown report.
func ExportMarkdown(entries []Entry) string {
	st := ComputeStats(entries)
	var sb strings.Builder
	sb.WriteString("# WTF-CLI Diagnostic History Report\n\n")
	fmt.Fprintf(&sb, "- **Generated:** %s\n", time.Now().UTC().Format(time.RFC3339))
	fmt.Fprintf(&sb, "- **Total Diagnoses:** %d\n", st.TotalDiagnoses)
	fmt.Fprintf(&sb, "- **Verified Fixes:** %d\n", st.VerifiedFixes)
	fmt.Fprintf(&sb, "- **Secrets Redacted:** %d\n\n", st.SecretsRedacted)

	if len(st.ByEcosystem) > 0 {
		sb.WriteString("## Breakdown by Ecosystem\n\n")
		keys := make([]string, 0, len(st.ByEcosystem))
		for k := range st.ByEcosystem {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(&sb, "- `%s`: %d\n", k, st.ByEcosystem[k])
		}
		sb.WriteString("\n")
	}

	sb.WriteString("## Entries\n\n")
	if len(entries) == 0 {
		sb.WriteString("_No history entries recorded._\n")
		return sb.String()
	}

	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		fmt.Fprintf(&sb, "### %s — `%s` (%s)\n\n", e.Timestamp.UTC().Format("2006-01-02 15:04 UTC"), e.Ecosystem, e.Category)
		fmt.Fprintf(&sb, "- **Problem:** %s\n", e.Problem)
		if e.Cause != "" {
			fmt.Fprintf(&sb, "- **Root Cause:** %s\n", e.Cause)
		}
		if e.Solution != "" {
			fmt.Fprintf(&sb, "- **Solution:** %s\n", e.Solution)
		}
		if e.SuggestedCmd != "" {
			fmt.Fprintf(&sb, "- **Command:** `%s`\n", e.SuggestedCmd)
		}
		fmt.Fprintf(&sb, "- **Risk:** %s | **Confidence:** %s | **Verified:** %t\n\n", e.Risk, e.Confidence, e.Verified)
	}
	return sb.String()
}

func saveAll(entries []Entry) error {
	path, err := FilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(storeData{Entries: entries}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o600)
}
