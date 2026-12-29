package cloud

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

const defaultCloudModel = "gpt-4o-mini"

// Client implements an OpenAI-compatible chat completions client.
type Client struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
	MaxRetries int
}

// NewClient creates a new OpenAI-compatible cloud client.
func NewClient(baseURL, apiKey string, timeout time.Duration) *Client {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		APIKey:     apiKey,
		HTTPClient: ai.NewHTTPClient(timeout),
		MaxRetries: 2,
	}
}

// Name returns the provider identifier.
func (c *Client) Name() string { return "cloud" }

// IsCloud returns true because requests leave the local machine.
func (c *Client) IsCloud() bool { return true }

type chatCompletionRequest struct {
	Model       string    `json:"model"`
	Messages    []message `json:"messages"`
	Temperature float64   `json:"temperature,omitempty"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message message `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// ListModels queries the OpenAI-compatible /models endpoint when available.
func (c *Client) ListModels(ctx context.Context) ([]string, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, errors.New("cloud API key is not configured (set AI_API_KEY)")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.APIKey)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, errors.New("cloud model discovery request failed")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cloud /models returned HTTP %d", resp.StatusCode)
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("failed parsing cloud model list: %w", err)
	}
	out := make([]string, 0, len(parsed.Data))
	for _, m := range parsed.Data {
		if m.ID != "" {
			out = append(out, m.ID)
		}
	}
	return out, nil
}

// Generate sends a chat completion request to an OpenAI-compatible API with bounded retries.
// It never includes the API key in returned error messages.
func (c *Client) Generate(ctx context.Context, req ai.Request) (*ai.Response, error) {
	if strings.TrimSpace(c.APIKey) == "" {
		return nil, errors.New("cloud API key is not configured (set AI_API_KEY)")
	}

	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = defaultCloudModel
	}

	msgs := make([]message, 0, 2)
	if req.SystemPrompt != "" {
		msgs = append(msgs, message{Role: "system", Content: req.SystemPrompt})
	}
	msgs = append(msgs, message{Role: "user", Content: req.UserPrompt})

	payload := chatCompletionRequest{
		Model:       model,
		Messages:    msgs,
		Temperature: req.Temperature,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	endpoint := c.BaseURL + "/chat/completions"
	attempts := c.MaxRetries + 1
	if attempts < 1 {
		attempts = 1
	}

	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt) * 400 * time.Millisecond
			if err := ai.RetrySleep(ctx, backoff); err != nil {
				return nil, err
			}
		}

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)

		resp, err := c.HTTPClient.Do(httpReq)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			// Do not expose raw URL/request error if it could include sensitive details
			lastErr = errors.New("cloud API request failed (network or timeout)")
			continue
		}

		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("failed reading cloud API response: %w", readErr)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			errMsg := fmt.Errorf("cloud API returned HTTP %d: %s", resp.StatusCode, sanitizeErrorBody(c.APIKey, string(raw)))
			if ai.IsRetryableStatus(resp.StatusCode) && attempt+1 < attempts {
				lastErr = errMsg
				continue
			}
			return nil, errMsg
		}

		var parsed chatCompletionResponse
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return nil, fmt.Errorf("failed parsing cloud API response: %w", err)
		}
		if parsed.Error != nil && parsed.Error.Message != "" {
			return nil, fmt.Errorf("cloud API error: %s", sanitizeErrorBody(c.APIKey, parsed.Error.Message))
		}
		if len(parsed.Choices) == 0 {
			return nil, errors.New("cloud API returned no choices")
		}

		usedModel := parsed.Model
		if usedModel == "" {
			usedModel = model
		}

		return &ai.Response{
			Content:  strings.TrimSpace(parsed.Choices[0].Message.Content),
			Model:    usedModel,
			Provider: "cloud",
		}, nil
	}

	return nil, lastErr
}

func sanitizeErrorBody(apiKey, raw string) string {
	cleaned := strings.TrimSpace(raw)
	if apiKey != "" {
		cleaned = strings.ReplaceAll(cleaned, apiKey, "[REDACTED_SECRET]")
	}
	if len(cleaned) > 400 {
		cleaned = cleaned[:400] + "..."
	}
	return cleaned
}
