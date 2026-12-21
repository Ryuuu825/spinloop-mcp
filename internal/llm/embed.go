package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type embedRequest struct {
	Model string   `json:"model"`
	Input []string `json:"input"`
}

type embedResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func QueryEmbedText(query string) string {
	query = strings.TrimSpace(query)
	return "Instruct: Retrieve Spinloop notes that match the search query\nQuery: " + query
}

func MapQueryEmbedText(query string) string {
	query = strings.TrimSpace(query)
	return "Instruct: Retrieve source excerpts from this workspace that answer the question\nQuery: " + query
}

func (c *Client) Embed(ctx context.Context, inputs []string) ([][]float32, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	cleaned := make([]string, len(inputs))
	for i, input := range inputs {
		cleaned[i] = strings.TrimSpace(input)
		if cleaned[i] == "" {
			cleaned[i] = "(empty)"
		}
	}

	vals := c.cfg.Get()
	payload := embedRequest{Model: vals.EmbedModel, Input: cleaned}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, vals.BaseURL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+vals.APIKey)
	req.Header.Set("User-Agent", userAgent)
	if vals.CFID != "" && vals.CFSecret != "" {
		req.Header.Set("CF-Access-Client-Id", vals.CFID)
		req.Header.Set("CF-Access-Client-Secret", vals.CFSecret)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embed http %d: %s", resp.StatusCode, clip(string(raw), 400))
	}

	var parsed embedResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode embed response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, fmt.Errorf("embed error: %s", parsed.Error.Message)
	}
	if len(parsed.Data) != len(cleaned) {
		return nil, fmt.Errorf("embed returned %d vectors for %d inputs", len(parsed.Data), len(cleaned))
	}

	out := make([][]float32, len(cleaned))
	for _, item := range parsed.Data {
		if item.Index < 0 || item.Index >= len(out) {
			return nil, fmt.Errorf("embed index %d out of range", item.Index)
		}
		if len(item.Embedding) == 0 {
			return nil, fmt.Errorf("embed returned an empty vector")
		}
		out[item.Index] = item.Embedding
	}
	for i, vec := range out {
		if len(vec) == 0 {
			return nil, fmt.Errorf("embed missing vector %d", i)
		}
	}
	return out, nil
}
