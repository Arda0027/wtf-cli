package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SupportedLanguages lists all supported UI/AI language codes.
var SupportedLanguages = map[string]string{
	"en": "English",
	"tr": "Turkish",
	"de": "German",
	"es": "Spanish",
	"fr": "French",
}

// Config holds all runtime and persistent configuration for WTF-CLI.
type Config struct {
	Provider              string   `json:"provider"`                  // "auto", "ollama", "cloud"
	OllamaURL             string   `json:"ollama_url"`                // Default: http://localhost:11434
	Model                 string   `json:"model"`                     // Preferred model override
	CloudBaseURL          string   `json:"cloud_base_url"`            // OpenAI-compatible base URL
	CloudAPIKey           string   `json:"cloud_api_key,omitempty"`   // Optional API key (prefer AI_API_KEY env)
	Language              string   `json:"language"`                  // UI language: en, tr, de, es, fr
	AILanguage            string   `json:"ai_language"`               // Optional separate AI output language
	LocalOnly             bool     `json:"local_only"`                // Strictly forbid cloud API calls
	CloudConsent          bool     `json:"cloud_consent"`             // Remember user consent for cloud disclosure
	MaxInputBytes         int      `json:"max_input_bytes"`           // Max stdin bytes to read
	RequestTimeoutSec     int      `json:"request_timeout_sec"`       // HTTP request timeout in seconds
	HistoryEnabled        bool     `json:"history_enabled"`           // Disabled by default (opt-in)
	MaxHistoryEntries     int      `json:"max_history_entries"`       // Max stored history records
	IncludeProjectContext bool     `json:"include_project_context"`   // Opt-in project context inspection
	CompactMode           bool     `json:"compact_mode"`              // Compact single-screen terminal output
	AccessibleMode        bool     `json:"accessible_mode"`           // Screen-reader-friendly plain layout
	TrustedPlugins        []string `json:"trusted_plugins,omitempty"` // Explicitly approved plugin IDs
}

// Default returns zero-configuration defaults for WTF-CLI.
func Default() *Config {
	return &Config{
		Provider:              "auto",
		OllamaURL:             "http://localhost:11434",
		Model:                 "",
		CloudBaseURL:          "https://api.openai.com/v1",
		CloudAPIKey:           "",
		Language:              "en",
		AILanguage:            "",
		LocalOnly:             false,
		CloudConsent:          false,
		MaxInputBytes:         65536, // 64 KB
		RequestTimeoutSec:     45,
		HistoryEnabled:        false,
		MaxHistoryEntries:     100,
		IncludeProjectContext: false,
		CompactMode:           false,
		AccessibleMode:        false,
	}
}

// Dir returns the configuration directory path.
func Dir() (string, error) {
	if override := strings.TrimSpace(os.Getenv("WTF_CONFIG_DIR")); override != "" {
		return override, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", fmt.Errorf("cannot determine config directory: %w", err)
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "wtf-cli"), nil
}

// FilePath returns the path to config.json.
func FilePath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

// Load reads configuration from disk, applies defaults, and overlays environment variables.
func Load() (*Config, error) {
	cfg := Default()

	path, err := FilePath()
	if err == nil {
		data, rerr := os.ReadFile(path)
		if rerr == nil {
			if jerr := json.Unmarshal(data, cfg); jerr != nil {
				return nil, fmt.Errorf("invalid config file %s: %w", path, jerr)
			}
		} else if !errors.Is(rerr, os.ErrNotExist) {
			return nil, fmt.Errorf("failed to read config file %s: %w", path, rerr)
		}
	}

	applyDefaults(cfg)
	applyEnvOverrides(cfg)
	return cfg, nil
}

// Save writes the configuration to disk with restrictive permissions (0600).
func Save(cfg *Config) error {
	if cfg == nil {
		return errors.New("config is nil")
	}
	applyDefaults(cfg)

	path, err := FilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}
	data = append(data, '\n')

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}
	return nil
}

// Set updates a named configuration key and validates its value.
func (c *Config) Set(key, value string) error {
	k := strings.ToLower(strings.TrimSpace(key))
	v := strings.TrimSpace(value)

	switch k {
	case "provider":
		lv := strings.ToLower(v)
		if lv != "auto" && lv != "ollama" && lv != "cloud" {
			return fmt.Errorf("invalid provider %q (must be auto, ollama, or cloud)", value)
		}
		c.Provider = lv
	case "ollama_url":
		if !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
			return fmt.Errorf("invalid ollama_url %q (must start with http:// or https://)", value)
		}
		c.OllamaURL = strings.TrimRight(v, "/")
	case "model":
		c.Model = v
	case "cloud_base_url":
		if !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
			return fmt.Errorf("invalid cloud_base_url %q (must start with http:// or https://)", value)
		}
		c.CloudBaseURL = strings.TrimRight(v, "/")
	case "cloud_api_key":
		c.CloudAPIKey = v
	case "language":
		lv := strings.ToLower(v)
		if _, ok := SupportedLanguages[lv]; !ok {
			return fmt.Errorf("unsupported language %q (supported: en, tr, de, es, fr)", value)
		}
		c.Language = lv
	case "ai_language":
		if v == "" {
			c.AILanguage = ""
			return nil
		}
		lv := strings.ToLower(v)
		if _, ok := SupportedLanguages[lv]; !ok {
			return fmt.Errorf("unsupported ai_language %q (supported: en, tr, de, es, fr, or empty)", value)
		}
		c.AILanguage = lv
	case "local_only":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("invalid boolean for local_only: %q", value)
		}
		c.LocalOnly = b
	case "cloud_consent":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("invalid boolean for cloud_consent: %q", value)
		}
		c.CloudConsent = b
	case "max_input_bytes":
		n, err := strconv.Atoi(v)
		if err != nil || n < 1024 || n > 10*1024*1024 {
			return fmt.Errorf("max_input_bytes must be between 1024 and 10485760")
		}
		c.MaxInputBytes = n
	case "request_timeout_sec":
		n, err := strconv.Atoi(v)
		if err != nil || n < 5 || n > 600 {
			return fmt.Errorf("request_timeout_sec must be between 5 and 600")
		}
		c.RequestTimeoutSec = n
	case "history_enabled":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("invalid boolean for history_enabled: %q", value)
		}
		c.HistoryEnabled = b
	case "max_history_entries":
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 10000 {
			return fmt.Errorf("max_history_entries must be between 1 and 10000")
		}
		c.MaxHistoryEntries = n
	case "include_project_context":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("invalid boolean for include_project_context: %q", value)
		}
		c.IncludeProjectContext = b
	case "compact_mode":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("invalid boolean for compact_mode: %q", value)
		}
		c.CompactMode = b
	case "accessible_mode":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("invalid boolean for accessible_mode: %q", value)
		}
		c.AccessibleMode = b
	default:
		return fmt.Errorf("unknown configuration key %q", key)
	}
	return nil
}

// Get retrieves a configuration value by key, masking secrets.
func (c *Config) Get(key string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(key))
	switch k {
	case "provider":
		return c.Provider, nil
	case "ollama_url":
		return c.OllamaURL, nil
	case "model":
		return c.Model, nil
	case "cloud_base_url":
		return c.CloudBaseURL, nil
	case "cloud_api_key":
		return maskSecret(c.CloudAPIKey), nil
	case "language":
		return c.Language, nil
	case "ai_language":
		return c.EffectiveAILanguage(), nil
	case "local_only":
		return strconv.FormatBool(c.LocalOnly), nil
	case "cloud_consent":
		return strconv.FormatBool(c.CloudConsent), nil
	case "max_input_bytes":
		return strconv.Itoa(c.MaxInputBytes), nil
	case "request_timeout_sec":
		return strconv.Itoa(c.RequestTimeoutSec), nil
	case "history_enabled":
		return strconv.FormatBool(c.HistoryEnabled), nil
	case "max_history_entries":
		return strconv.Itoa(c.MaxHistoryEntries), nil
	case "include_project_context":
		return strconv.FormatBool(c.IncludeProjectContext), nil
	case "compact_mode":
		return strconv.FormatBool(c.CompactMode), nil
	case "accessible_mode":
		return strconv.FormatBool(c.AccessibleMode), nil
	default:
		return "", fmt.Errorf("unknown configuration key %q", key)
	}
}

// IsPluginTrusted reports whether a plugin ID has been explicitly approved by the user.
func (c *Config) IsPluginTrusted(id string) bool {
	for _, p := range c.TrustedPlugins {
		if p == id {
			return true
		}
	}
	return false
}

// TrustPlugin adds a plugin ID to the trusted allowlist if not already present.
func (c *Config) TrustPlugin(id string) {
	if id == "" || c.IsPluginTrusted(id) {
		return
	}
	c.TrustedPlugins = append(c.TrustedPlugins, id)
}

// UntrustPlugin removes a plugin ID from the trusted allowlist.
func (c *Config) UntrustPlugin(id string) {
	filtered := c.TrustedPlugins[:0]
	for _, p := range c.TrustedPlugins {
		if p != id {
			filtered = append(filtered, p)
		}
	}
	c.TrustedPlugins = filtered
}

// EffectiveAILanguage returns AILanguage if set, otherwise Language.
func (c *Config) EffectiveAILanguage() string {
	if c.AILanguage != "" {
		return c.AILanguage
	}
	if c.Language != "" {
		return c.Language
	}
	return "en"
}

// RedactedCopy returns a shallow copy with secrets masked for safe display.
func (c *Config) RedactedCopy() *Config {
	cp := *c
	cp.CloudAPIKey = maskSecret(cp.CloudAPIKey)
	if len(c.TrustedPlugins) > 0 {
		cp.TrustedPlugins = append([]string(nil), c.TrustedPlugins...)
	}
	return &cp
}

func applyDefaults(cfg *Config) {
	def := Default()
	if cfg.Provider == "" {
		cfg.Provider = def.Provider
	}
	if cfg.OllamaURL == "" {
		cfg.OllamaURL = def.OllamaURL
	}
	if cfg.CloudBaseURL == "" {
		cfg.CloudBaseURL = def.CloudBaseURL
	}
	if cfg.Language == "" {
		cfg.Language = def.Language
	}
	if cfg.MaxInputBytes <= 0 {
		cfg.MaxInputBytes = def.MaxInputBytes
	}
	if cfg.RequestTimeoutSec <= 0 {
		cfg.RequestTimeoutSec = def.RequestTimeoutSec
	}
	if cfg.MaxHistoryEntries <= 0 {
		cfg.MaxHistoryEntries = def.MaxHistoryEntries
	}
}

func applyEnvOverrides(cfg *Config) {
	if v := strings.TrimSpace(os.Getenv("AI_API_KEY")); v != "" {
		cfg.CloudAPIKey = v
	}
	if v := strings.TrimSpace(os.Getenv("AI_BASE_URL")); v != "" {
		cfg.CloudBaseURL = strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("AI_MODEL")); v != "" {
		cfg.Model = v
	}
	if v := strings.TrimSpace(os.Getenv("WTF_OLLAMA_URL")); v != "" {
		cfg.OllamaURL = strings.TrimRight(v, "/")
	} else if v := strings.TrimSpace(os.Getenv("OLLAMA_HOST")); v != "" {
		if !strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") {
			v = "http://" + v
		}
		cfg.OllamaURL = strings.TrimRight(v, "/")
	}
	if v := strings.TrimSpace(os.Getenv("WTF_LOCAL_ONLY")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.LocalOnly = b
		}
	}
	if v := strings.TrimSpace(os.Getenv("WTF_LANG")); v != "" {
		lv := strings.ToLower(v)
		if _, ok := SupportedLanguages[lv]; ok {
			cfg.Language = lv
		}
	}
}

func maskSecret(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "[REDACTED_SECRET]"
	}
	return s[:3] + "..." + s[len(s)-4:] + " [REDACTED]"
}
