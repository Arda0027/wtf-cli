package provider

import (
	"context"
	"fmt"
	"time"

	"github.com/wtf-cli/wtf-cli/internal/ai"
	"github.com/wtf-cli/wtf-cli/internal/cloud"
	"github.com/wtf-cli/wtf-cli/internal/config"
	"github.com/wtf-cli/wtf-cli/internal/ollama"
)

// Resolve selects the appropriate AI provider according to configuration and availability.
// Local Ollama is always preferred in "auto" mode.
func Resolve(ctx context.Context, cfg *config.Config) (ai.Provider, error) {
	timeout := time.Duration(cfg.RequestTimeoutSec) * time.Second

	switch cfg.Provider {
	case "ollama":
		ol := ollama.NewClient(cfg.OllamaURL, timeout)
		if err := ol.Ping(ctx); err != nil {
			return nil, fmt.Errorf("ollama unavailable at %s: %w", cfg.OllamaURL, err)
		}
		return ol, nil

	case "cloud":
		if cfg.LocalOnly {
			return nil, ai.ErrLocalOnlyBlocked
		}
		if cfg.CloudAPIKey == "" {
			return nil, fmt.Errorf("cloud provider selected but AI_API_KEY is not set")
		}
		return cloud.NewClient(cfg.CloudBaseURL, cfg.CloudAPIKey, timeout), nil

	default: // "auto"
		ol := ollama.NewClient(cfg.OllamaURL, timeout)
		if err := ol.Ping(ctx); err == nil {
			return ol, nil
		}
		if !cfg.LocalOnly && cfg.CloudAPIKey != "" {
			return cloud.NewClient(cfg.CloudBaseURL, cfg.CloudAPIKey, timeout), nil
		}
		return nil, fmt.Errorf("%w: Ollama is not reachable at %s and no cloud API key (AI_API_KEY) is configured", ai.ErrNoProviderAvailable, cfg.OllamaURL)
	}
}

// DiscoverModels lists installed local Ollama models (and cloud models if explicitly configured).
func DiscoverModels(ctx context.Context, cfg *config.Config) (ollamaModels []string, activeProvider string, err error) {
	timeout := time.Duration(cfg.RequestTimeoutSec) * time.Second
	if cfg.Provider == "cloud" {
		if cfg.LocalOnly {
			return nil, "cloud", ai.ErrLocalOnlyBlocked
		}
		cl := cloud.NewClient(cfg.CloudBaseURL, cfg.CloudAPIKey, timeout)
		models, merr := cl.ListModels(ctx)
		return models, "cloud", merr
	}

	ol := ollama.NewClient(cfg.OllamaURL, timeout)
	if pingErr := ol.Ping(ctx); pingErr == nil {
		models, merr := ol.ListModels(ctx)
		return models, "ollama", merr
	} else if cfg.Provider == "ollama" {
		return nil, "ollama", pingErr
	}

	if !cfg.LocalOnly && cfg.CloudAPIKey != "" {
		cl := cloud.NewClient(cfg.CloudBaseURL, cfg.CloudAPIKey, timeout)
		models, merr := cl.ListModels(ctx)
		return models, "cloud", merr
	}
	return nil, "none", ai.ErrNoProviderAvailable
}
