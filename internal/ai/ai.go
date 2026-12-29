package ai

import (
	"context"
	"errors"
	"net/http"
	"time"
)

// Request represents a prompt sent to an AI provider.
type Request struct {
	SystemPrompt string
	UserPrompt   string
	Model        string
	Temperature  float64
}

// Response represents a completion returned by an AI provider.
type Response struct {
	Content  string
	Model    string
	Provider string
}

// Provider is the common interface for local (Ollama) and cloud (OpenAI-compatible) backends.
type Provider interface {
	Name() string
	IsCloud() bool
	Generate(ctx context.Context, req Request) (*Response, error)
}

// ModelLister is an optional interface implemented by providers that support listing models.
type ModelLister interface {
	ListModels(ctx context.Context) ([]string, error)
}

var (
	// ErrNoProviderAvailable indicates neither local Ollama nor a configured cloud API is usable.
	ErrNoProviderAvailable = errors.New("no AI provider available")
	// ErrLocalOnlyBlocked indicates a cloud provider was requested while local_only is enabled.
	ErrLocalOnlyBlocked = errors.New("cloud AI is disabled because local_only mode is enabled")
)

// NewHTTPClient creates a pooled HTTP client with bounded request timeout.
func NewHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	transport := &http.Transport{
		MaxIdleConns:        16,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     60 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

// RetrySleep waits for d or exits early when ctx is cancelled.
func RetrySleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// IsRetryableStatus reports whether an HTTP status code warrants a bounded retry.
func IsRetryableStatus(code int) bool {
	return code == http.StatusTooManyRequests ||
		code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout
}
