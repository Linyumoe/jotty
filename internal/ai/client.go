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

const (
	// chatAttempts caps transient retries (network blips, 429, 5xx) so one
	// hiccup does not burn a daily call slot on a failed attempt.
	chatAttempts = 2
	// chatRetryWait is the fixed pause between the two attempts.
	chatRetryWait = 400 * time.Millisecond
)

// normalizeBaseURL accepts the common shapes owners paste into the settings
// form: a base URL (…/v1), a root URL without a path, or the full endpoint
// (…/chat/completions). It always returns a base whose path can be suffixed
// with /chat/completions.
func normalizeBaseURL(raw string) (string, error) {
	base := strings.TrimSpace(raw)
	if base == "" {
		return "", errors.New("模型接口地址为空")
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("模型接口地址必须是 http(s) URL")
	}
	u.Fragment = ""
	p := strings.TrimRight(u.Path, "/")
	p = strings.TrimSuffix(p, "/chat/completions")
	if p == "" || p == "/" {
		// OpenAI-compatible servers expose the chat endpoint under /v1.
		p = "/v1"
	}
	u.Path = p
	return strings.TrimRight(u.String(), "/"), nil
}

// NewClient validates the base URL and returns a client.
func NewClient(cfg Config) (*Client, error) {
	base, err := normalizeBaseURL(cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return nil, errors.New("模型名称为空")
	}
	return &Client{
		baseURL: base,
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

// chatContent decodes a message content field that OpenAI-compatible servers
// return either as a plain string or as an array of content parts
// (e.g. [{"type":"text","text":"…"}]). Both shapes collapse to plain text.
type chatContent string

func (c *chatContent) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*c = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*c = chatContent(s)
		return nil
	}
	if b[0] == '[' {
		var parts []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal(b, &parts); err != nil {
			return err
		}
		var sb strings.Builder
		for _, p := range parts {
			if p.Text != "" {
				sb.WriteString(p.Text)
			}
		}
		*c = chatContent(sb.String())
		return nil
	}
	// Unknown shapes (numbers, objects) are ignored so one odd field does not
	// fail the whole response; the caller reports an empty reply instead.
	*c = ""
	return nil
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content          chatContent `json:"content"`
			ReasoningContent chatContent `json:"reasoning_content"`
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

// clipRunes truncates s to at most n runes and appends an ellipsis, keeping
// the result valid UTF-8 (byte slicing would cut multi-byte characters).
func clipRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n]) + "…"
}

// apiErrorMessage pulls a readable message out of an error response body:
// OpenAI-style {"error":{"message":"…"}} / {"error":"…"} / {"message":"…"},
// falling back to the raw body.
func apiErrorMessage(raw []byte) string {
	trim := strings.TrimSpace(string(raw))
	if trim == "" {
		return ""
	}
	var env struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if err := json.Unmarshal([]byte(trim), &env); err == nil {
		var nested struct {
			Message string `json:"message"`
		}
		if len(env.Error) > 0 {
			if err := json.Unmarshal(env.Error, &nested); err == nil && strings.TrimSpace(nested.Message) != "" {
				return nested.Message
			}
			var plain string
			if err := json.Unmarshal(env.Error, &plain); err == nil && strings.TrimSpace(plain) != "" {
				return plain
			}
		}
		if strings.TrimSpace(env.Message) != "" {
			return env.Message
		}
	}
	return trim
}

// Chat sends one chat completion request, retrying once on transient failures
// (network errors, HTTP 429 / 5xx). Non-retryable errors (401, 400, malformed
// responses) return immediately.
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
	var lastErr error
	for attempt := 0; attempt < chatAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, fmt.Errorf("请求模型接口失败: %w", ctx.Err())
			case <-time.After(chatRetryWait):
			}
		}
		res, retryable, cerr := c.chatOnce(ctx, body)
		if cerr == nil {
			return res, nil
		}
		lastErr = cerr
		if !retryable {
			return nil, cerr
		}
	}
	return nil, lastErr
}

func (c *Client) chatOnce(ctx context.Context, body []byte) (*ChatResult, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// Some relays behind Cloudflare reject the default Go user agent.
	req.Header.Set("User-Agent", "jotty")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		// Network-level failures are retried unless the caller's context ended.
		retryable := ctx.Err() == nil && !errors.Is(err, context.Canceled)
		return nil, retryable, fmt.Errorf("请求模型接口失败: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, true, fmt.Errorf("读取模型响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := apiErrorMessage(raw)
		if msg == "" {
			msg = "无响应内容"
		}
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return nil, retryable, fmt.Errorf("模型接口返回 %d: %s", resp.StatusCode, clipRunes(msg, 180))
	}
	var out chatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, false, errors.New("模型响应不是合法 JSON")
	}
	if out.Error != nil && strings.TrimSpace(out.Error.Message) != "" {
		return nil, false, fmt.Errorf("模型接口错误: %s", clipRunes(out.Error.Message, 180))
	}
	if len(out.Choices) == 0 {
		return nil, false, errors.New("模型响应缺少 choices")
	}
	msg := out.Choices[0].Message
	content := strings.TrimSpace(string(msg.Content))
	rawReply := string(msg.Content)
	reasoning := strings.TrimSpace(string(msg.ReasoningContent))
	if content == "" && reasoning != "" {
		// Some OpenAI-compatible reasoning models put the whole reply in
		// reasoning_content and leave content empty. Fall back so we don't
		// discard a usable reply.
		rawReply = string(msg.ReasoningContent)
		content = reasoning
	}
	return &ChatResult{
		Content:          content,
		Raw:              rawReply,
		PromptTokens:     out.Usage.PromptTokens,
		CompletionTokens: out.Usage.CompletionTokens,
	}, false, nil
}
