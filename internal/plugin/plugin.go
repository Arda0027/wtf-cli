package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/wtf-cli/wtf-cli/internal/config"
	"github.com/wtf-cli/wtf-cli/internal/privacy"
)

// ProtocolVersion defines the versioned JSON contract between WTF-CLI and external plugins.
const ProtocolVersion = "wtf-plugin/v1"

// CurrentCLIVersion is used to verify plugin compatibility constraints.
const CurrentCLIVersion = "1.0.0"

const maxPluginOutputBytes = 64 * 1024

var validIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,48}$`)

// Permission enumerates sandboxed capabilities an external plugin may declare.
type Permission string

const (
	PermReadSanitizedInput Permission = "read_sanitized_input"
	PermSuggestCommands    Permission = "suggest_commands"
)

// Manifest describes a community analyzer plugin stored in plugin.json.
type Manifest struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	Version         string       `json:"version"`
	ProtocolVersion string       `json:"protocol_version"`
	MinCLIVersion   string       `json:"min_cli_version"`
	Description     string       `json:"description"`
	Author          string       `json:"author"`
	Command         string       `json:"command"`
	Args            []string     `json:"args,omitempty"`
	Permissions     []Permission `json:"permissions"`
	Ecosystems      []string     `json:"ecosystems"`
}

// Input is the sanitized JSON request piped to an external plugin on stdin.
type Input struct {
	ProtocolVersion string `json:"protocol_version"`
	SanitizedText   string `json:"sanitized_text"`
	EcosystemHint   string `json:"ecosystem_hint,omitempty"`
}

// Output is the structured JSON response expected from an external plugin on stdout.
type Output struct {
	Matched      bool     `json:"matched"`
	Category     string   `json:"category,omitempty"`
	Problem      string   `json:"problem,omitempty"`
	Cause        string   `json:"cause,omitempty"`
	Explanation  string   `json:"explanation,omitempty"`
	Solution     string   `json:"solution,omitempty"`
	Command      string   `json:"command,omitempty"`
	Alternatives []string `json:"alternatives,omitempty"`
	Confidence   string   `json:"confidence,omitempty"`
}

// Analyzer defines the Go in-process interface for modular technology analyzers.
type Analyzer interface {
	ID() string
	Analyze(ctx context.Context, in Input) (*Output, error)
}

// Dir returns the directory where user-installed plugins live.
func Dir() (string, error) {
	cfgDir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfgDir, "plugins"), nil
}

// Validate checks manifest fields, protocol version, permissions, and CLI compatibility.
func Validate(m Manifest) error {
	if !validIDPattern.MatchString(m.ID) {
		return fmt.Errorf("invalid plugin id %q (must match %s)", m.ID, validIDPattern.String())
	}
	if strings.TrimSpace(m.Name) == "" {
		return errors.New("plugin name is required")
	}
	if m.ProtocolVersion != ProtocolVersion {
		return fmt.Errorf("incompatible plugin protocol %q (expected %q)", m.ProtocolVersion, ProtocolVersion)
	}
	if m.MinCLIVersion != "" && compareSemver(CurrentCLIVersion, m.MinCLIVersion) < 0 {
		return fmt.Errorf("plugin %q requires WTF-CLI >= %s (current: %s)", m.ID, m.MinCLIVersion, CurrentCLIVersion)
	}
	if strings.TrimSpace(m.Command) == "" {
		return errors.New("plugin command is required")
	}
	if strings.Contains(m.Command, "..") {
		return errors.New("plugin command must not contain parent path traversal '..'")
	}
	for _, p := range m.Permissions {
		if p != PermReadSanitizedInput && p != PermSuggestCommands {
			return fmt.Errorf("unsupported plugin permission %q", p)
		}
	}
	return nil
}

// Discover reads plugin manifests from the plugin directory WITHOUT executing any plugin code.
func Discover() ([]Manifest, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	var manifests []Manifest
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		mPath := filepath.Join(dir, ent.Name(), "plugin.json")
		m, err := LoadManifest(mPath)
		if err != nil {
			continue
		}
		manifests = append(manifests, m)
	}
	return manifests, nil
}

// LoadManifest reads and validates a single plugin.json file without executing it.
func LoadManifest(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("invalid plugin manifest %s: %w", path, err)
	}
	if err := Validate(m); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Execute runs an explicitly trusted external plugin with Privacy-Shield-sanitized input,
// a strict timeout, and bounded output parsing.
func Execute(ctx context.Context, cfg *config.Config, m Manifest, pluginDir string, rawInput string) (*Output, error) {
	if err := Validate(m); err != nil {
		return nil, err
	}
	if cfg == nil || !cfg.IsPluginTrusted(m.ID) {
		return nil, fmt.Errorf("plugin %q is not trusted; run `wtf plugin trust %s` after inspecting its manifest", m.ID, m.ID)
	}

	// Enforce Privacy Shield before passing anything to external plugins.
	san := privacy.Sanitize(rawInput)
	inPayload, err := json.Marshal(Input{
		ProtocolVersion: ProtocolVersion,
		SanitizedText:   san.Sanitized,
	})
	if err != nil {
		return nil, err
	}

	execCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	cmdPath := m.Command
	if !filepath.IsAbs(cmdPath) && pluginDir != "" && (strings.Contains(cmdPath, "/") || strings.Contains(cmdPath, `\`)) {
		cmdPath = filepath.Join(pluginDir, cmdPath)
	}

	cmd := exec.CommandContext(execCtx, cmdPath, m.Args...)
	cmd.Stdin = bytes.NewReader(inPayload)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("plugin %s failed: %v (%s)", m.ID, err, strings.TrimSpace(stderr.String()))
	}
	if stdout.Len() > maxPluginOutputBytes {
		return nil, fmt.Errorf("plugin %s exceeded maximum output limit (%d bytes)", m.ID, maxPluginOutputBytes)
	}

	var out Output
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		return nil, fmt.Errorf("plugin %s returned invalid JSON: %w", m.ID, err)
	}
	// Sanitize plugin output as defense-in-depth
	out.Problem = privacy.Sanitize(out.Problem).Sanitized
	out.Cause = privacy.Sanitize(out.Cause).Sanitized
	out.Explanation = privacy.Sanitize(out.Explanation).Sanitized
	out.Solution = privacy.Sanitize(out.Solution).Sanitized
	out.Command = privacy.Sanitize(out.Command).Sanitized
	return &out, nil
}

func compareSemver(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(a, "v"), ".")
	pb := strings.Split(strings.TrimPrefix(b, "v"), ".")
	for len(pa) < 3 {
		pa = append(pa, "0")
	}
	for len(pb) < 3 {
		pb = append(pb, "0")
	}
	for i := 0; i < 3; i++ {
		var va, vb int
		fmt.Sscanf(pa[i], "%d", &va)
		fmt.Sscanf(pb[i], "%d", &vb)
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}
