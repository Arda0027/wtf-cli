package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/wtf-cli/wtf-cli/internal/ai"
)

// PreferredModels lists locally installed Ollama models in priority order.
var PreferredModels = []string{
	"qwen2.5-coder",
	"llama3.2",
	"codellama",
	"deepseek-coder",
	"mistral",
	"llama3.1",
}

// Client communicates with a local Ollama HTTP API.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
	MaxRetries int
}

// NewClient creates a new Ollama client with bounded timeouts and connection pooling.
func NewClient(baseURL string, timeout time.Duration) *Client {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: ai.NewHTTPClient(timeout),
		MaxRetries: 2,
	}
}

// Name returns the provider identifier.
func (c *Client) Name() string { return "ollama" }

// IsCloud returns false because Ollama runs locally.
func (c *Client) IsCloud() bool { return false }

type tagsResponse struct {
	Models []struct {
		Name string `json:"name"`
	} `json:"models"`
}

// Ping checks whether the Ollama daemon is reachable.
func (c *Client) Ping(ctx context.Context) error {
	pCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(pCtx, http.MethodGet, c.BaseURL+"/api/tags", nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ollama returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// ListModels returns the names of all locally installed Ollama models.
func (c *Client) ListModels(ctx context.Context) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to Ollama at %s: %w", c.BaseURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ollama /api/tags returned HTTP %d", resp.StatusCode)
	}

	var parsed tagsResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("failed to parse Ollama model list: %w", err)
	}

	models := make([]string, 0, len(parsed.Models))
	for _, m := range parsed.Models {
		if m.Name != "" {
			models = append(models, m.Name)
		}
	}
	return models, nil
}

// SelectModel picks the requested model (if installed) or the best preferred local model.
// It never downloads a model automatically.
func SelectModel(installed []string, requested string) (string, error) {
	if len(installed) == 0 {
		return "", errors.New("no Ollama models installed locally; run `ollama pull qwen2.5-coder` or `ollama pull llama3.2`")
	}

	if requested != "" {
		reqLower := strings.ToLower(requested)
		for _, m := range installed {
			if strings.ToLower(m) == reqLower || strings.HasPrefix(strings.ToLower(m), reqLower+":") {
				return m, nil
			}
		}
		return "", fmt.Errorf("requested model %q is not installed locally (run `ollama pull %s` if you want to install it)", requested, requested)
	}

	for _, pref := range PreferredModels {
		for _, m := range installed {
			ml := strings.ToLower(m)
			if ml == pref || strings.HasPrefix(ml, pref+":") {
				return m, nil
			}
		}
	}

	// Fall back to the first available local model
	return installed[0], nil
}

type chatRequest struct {
	Model    string         `json:"model"`
	Messages []chatMessage  `json:"messages"`
	Stream   bool           `json:"stream"`
	Options  map[string]any `json:"options,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatResponse struct {
	Model   string      `json:"model"`
	Message chatMessage `json:"message"`
	Error   string      `json:"error,omitempty"`
}

// Generate sends a chat completion request to the local Ollama instance with bounded retries.
func (c *Client) Generate(ctx context.Context, req ai.Request) (*ai.Response, error) {
	installed, err := c.ListModels(ctx)
	if err != nil {
		return nil, err
	}
	model, err := SelectModel(installed, req.Model)
	if err != nil {
		return nil, err
	}

	messages := make([]chatMessage, 0, 2)
	if req.SystemPrompt != "" {
		messages = append(messages, chatMessage{Role: "system", Content: req.SystemPrompt})
	}
	messages = append(messages, chatMessage{Role: "user", Content: req.UserPrompt})

	payload := chatRequest{
		Model:    model,
		Messages: messages,
		Stream:   false,
	}
	if req.Temperature > 0 {
		payload.Options = map[string]any{"temperature": req.Temperature}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	attempts := c.MaxRetries + 1
	if attempts < 1 {
		attempts = 1
	}

	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 250 * time.Millisecond
			if err := ai.RetrySleep(ctx, backoff); err != nil {
				return nil, err
			}
		}

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/chat", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := c.HTTPClient.Do(httpReq)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = fmt.Errorf("ollama request failed: %w", err)
			continue
		}

		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("failed reading ollama response: %w", readErr)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			errMsg := fmt.Errorf("ollama returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
			if ai.IsRetryableStatus(resp.StatusCode) && attempt+1 < attempts {
				lastErr = errMsg
				continue
			}
			return nil, errMsg
		}

		var parsed chatResponse
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, fmt.Errorf("failed parsing ollama response: %w", err)
		}
		if parsed.Error != "" {
			return nil, fmt.Errorf("ollama error: %s", parsed.Error)
		}

		return &ai.Response{
			Content:  strings.TrimSpace(parsed.Message.Content),
			Model:    model,
			Provider: "ollama",
		}, nil
	}

	return nil, lastErr
}
