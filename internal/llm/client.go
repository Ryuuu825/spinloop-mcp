package llm

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"spinloop-mcp/internal/config"
)

const userAgent = "spinloop-mcp/0.1.0"

type Client struct {
	cfg        *config.Store
	httpClient *http.Client
	sessionID  string
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type jsonSchemaFormat struct {
	Type       string         `json:"type"`
	JSONSchema map[string]any `json:"json_schema"`
}

type jsonObjectFormat struct {
	Type string `json:"type"`
}

type chatRequest struct {
	Model           string    `json:"model"`
	Messages        []Message `json:"messages"`
	Temperature     *float64  `json:"temperature,omitempty"`
	ReasoningEffort string    `json:"reasoning_effort,omitempty"`
	ResponseFormat  any       `json:"response_format,omitempty"`
}

var defaultTemperature = 0.4

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func New(cfg *config.Store) *Client {
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 0,
		},
		sessionID: newSessionID(),
	}
}

func (c *Client) Model() string { return c.cfg.Get().ExplainModel }

func (c *Client) ReviseModel() string { return c.cfg.Get().ReviseModel }

func (c *Client) EmbedModel() string { return c.cfg.Get().EmbedModel }

func (c *Client) CompleteText(ctx context.Context, system, user string) (string, error) {
	return c.completeText(ctx, system, user, c.cfg.Get().ExplainModel)
}

func (c *Client) CompleteRevise(ctx context.Context, system, user string) (string, error) {
	return c.completeText(ctx, system, user, c.cfg.Get().ReviseModel)
}

func (c *Client) completeText(ctx context.Context, system, user, model string) (string, error) {
	messages := []Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}
	attempts := []chatRequest{
		c.request(model, messages, "low", nil),
		c.request(model, messages, "", nil),
	}

	var lastErr error
	for i, req := range attempts {
		if i > 0 && sameAttempt(attempts[i-1], req) {
			continue
		}
		text, err := c.do(ctx, req)
		if err == nil {
			return text, nil
		}
		if text, retryErr, ok := c.retryWithoutTemperature(ctx, req, err); ok {
			if retryErr == nil {
				return text, nil
			}
			err = retryErr
		}
		lastErr = err
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if !retryable(err) {
			return "", err
		}
	}
	return "", lastErr
}

func (c *Client) CompleteJSON(ctx context.Context, system, user, schemaName string, schema map[string]any) (string, error) {
	messages := []Message{
		{Role: "system", Content: system},
		{Role: "user", Content: user},
	}

	model := c.cfg.Get().ExplainModel
	attempts := []chatRequest{
		c.request(model, messages, "low", schemaFormat(schemaName, schema)),
		c.request(model, messages, "", schemaFormat(schemaName, schema)),
		c.request(model, messages, "low", jsonObjectFormat{Type: "json_object"}),
		c.request(model, messages, "", jsonObjectFormat{Type: "json_object"}),
		c.request(model, messages, "low", nil),
		c.request(model, messages, "", nil),
	}

	var lastErr error
	for i, req := range attempts {
		if i > 0 && sameAttempt(attempts[i-1], req) {
			continue
		}
		text, err := c.do(ctx, req)
		if err == nil {
			return text, nil
		}
		if text, retryErr, ok := c.retryWithoutTemperature(ctx, req, err); ok {
			if retryErr == nil {
				return text, nil
			}
			err = retryErr
		}
		lastErr = err
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		if !retryable(err) {
			return "", err
		}
	}
	return "", lastErr
}

func (c *Client) retryWithoutTemperature(ctx context.Context, req chatRequest, err error) (string, error, bool) {
	if req.Temperature == nil || err == nil || !strings.Contains(strings.ToLower(err.Error()), "temperature") {
		return "", err, false
	}
	req.Temperature = nil
	text, retryErr := c.do(ctx, req)
	return text, retryErr, true
}

func (c *Client) request(model string, messages []Message, effort string, format any) chatRequest {
	req := chatRequest{
		Model:           model,
		Messages:        messages,
		ReasoningEffort: effort,
		ResponseFormat:  format,
	}
	if !omitTemperature(model) {
		temp := defaultTemperature
		req.Temperature = &temp
	}
	return req
}

func omitTemperature(model string) bool {
	name := strings.ToLower(strings.TrimSpace(model))
	return strings.Contains(name, "claude-haiku") || strings.Contains(name, "haiku-5")
}

func (c *Client) do(ctx context.Context, payload chatRequest) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	vals := c.cfg.Get()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, vals.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+vals.APIKey)
	req.Header.Set("User-Agent", userAgent)
	if isOpenCode(vals.BaseURL) {
		req.Header.Set("x-opencode-session", c.sessionID)
	}
	if vals.CFID != "" && vals.CFSecret != "" {
		req.Header.Set("CF-Access-Client-Id", vals.CFID)
		req.Header.Set("CF-Access-Client-Secret", vals.CFSecret)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("llm http %d: %s", resp.StatusCode, clip(string(raw), 400))
	}

	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("decode llm response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return "", fmt.Errorf("llm error: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return "", fmt.Errorf("llm returned no choices")
	}

	text, err := decodeContent(parsed.Choices[0].Message.Content)
	if err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", fmt.Errorf("llm returned empty content")
	}
	return text, nil
}

func schemaFormat(name string, schema map[string]any) jsonSchemaFormat {
	return jsonSchemaFormat{
		Type: "json_schema",
		JSONSchema: map[string]any{
			"name":   name,
			"strict": true,
			"schema": schema,
		},
	}
}

func decodeContent(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return asString, nil
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		var b strings.Builder
		for _, part := range parts {
			if part.Text != "" {
				b.WriteString(part.Text)
			}
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("unsupported llm content shape")
}

func retryable(err error) bool {
	msg := strings.ToLower(err.Error())
	needles := []string{
		"reasoning_effort",
		"response_format",
		"json_schema",
		"json_object",
		"temperature",
		"unknown field",
		"unrecognized",
		"not supported",
		"invalid_request",
		"http 422",
	}
	for _, needle := range needles {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

func sameAttempt(a, b chatRequest) bool {
	return a.ReasoningEffort == b.ReasoningEffort && fmt.Sprintf("%T", a.ResponseFormat) == fmt.Sprintf("%T", b.ResponseFormat)
}

func isOpenCode(baseURL string) bool {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return strings.Contains(strings.ToLower(baseURL), "opencode.ai")
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "opencode.ai" || strings.HasSuffix(host, ".opencode.ai")
}

func newSessionID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("spinloop-%d", time.Now().UnixNano())
	}
	raw[6] = (raw[6] & 0x0f) | 0x40
	raw[8] = (raw[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:])
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
