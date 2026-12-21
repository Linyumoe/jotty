package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Config is the shared OpenAI-compatible endpoint configuration.
type Config struct {
	BaseURL string
	APIKey  string
	Model   string
}

// Message is one chat message.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatResult is the parsed assistant reply plus token usage.
// Raw keeps the original message content for diagnostics when Content is empty
// (e.g. a reasoning model returned only reasoning_content, or a malformed JSON
// reply); it is truncated and never shown to end users without escaping.
type ChatResult struct {
	Content          string
	Raw              string
	PromptTokens     int
	CompletionTokens int
}

// Client calls an OpenAI-compatible /chat/completions endpoint.
type Client struct {
	baseURL string
	apiKey  string
	model   string
	http    *http.Client
}

// NewClient validates the base URL and returns a client.
func NewClient(cfg Config) (*Client, error) {
	base := strings.TrimSpace(cfg.BaseURL)
	if base == "" {
		return nil, errors.New("模型接口地址为空")
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("模型接口地址必须是 http(s) URL")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return nil, errors.New("模型名称为空")
	}
	return &Client{
		baseURL: strings.TrimRight(base, "/"),
		apiKey:  strings.TrimSpace(cfg.APIKey),
		model:   strings.TrimSpace(cfg.Model),
		http:    &http.Client{Timeout: 60 * time.Second},
	}, nil
}

type chatRequest struct {
	Model       string    `json:"model"`
	Messages    []Message `json:"messages"`
	Temperature float64   `json:"temperature"`
	MaxTokens   int       `json:"max_tokens"`
	Stream      bool      `json:"stream"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Chat sends one chat completion request.
func (c *Client) Chat(ctx context.Context, messages []Message, temperature float64, maxTokens int) (*ChatResult, error) {
	if maxTokens <= 0 {
		maxTokens = 300
	}
	body, err := json.Marshal(chatRequest{
		Model:       c.model,
		Messages:    messages,
		Temperature: temperature,
		MaxTokens:   maxTokens,
		Stream:      false,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求模型接口失败: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, fmt.Errorf("读取模型响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 180 {
			msg = msg[:180]
		}
		return nil, fmt.Errorf("模型接口返回 %d: %s", resp.StatusCode, msg)
	}
	var out chatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("模型响应不是合法 JSON")
	}
	if out.Error != nil && out.Error.Message != "" {
		return nil, fmt.Errorf("模型接口错误: %s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		return nil, errors.New("模型响应缺少 choices")
	}
	msg := out.Choices[0].Message
	content := strings.TrimSpace(msg.Content)
	rawReply := msg.Content
	if content == "" && strings.TrimSpace(msg.ReasoningContent) != "" {
		// Some OpenAI-compatible reasoning models put the whole reply in
		// reasoning_content and leave content empty. Fall back so we don't
		// discard a usable reply.
		rawReply = msg.ReasoningContent
		content = strings.TrimSpace(msg.ReasoningContent)
	}
	return &ChatResult{
		Content:          content,
		Raw:              rawReply,
		PromptTokens:     out.Usage.PromptTokens,
		CompletionTokens: out.Usage.CompletionTokens,
	}, nil
}
