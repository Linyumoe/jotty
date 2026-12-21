package ai

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestChatContentAndReasoningFallback(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		want    string
		wantRaw string
	}{
		{
			name:    "standard content",
			body:    `{"choices":[{"message":{"content":"你好"}}],"usage":{"prompt_tokens":3,"completion_tokens":5}}`,
			want:    "你好",
			wantRaw: "你好",
		},
		{
			name:    "reasoning only (content empty)",
			body:    `{"choices":[{"message":{"content":"","reasoning_content":"思考后的正文"}}],"usage":{}}`,
			want:    "思考后的正文",
			wantRaw: "思考后的正文",
		},
		{
			name:    "content wins over reasoning",
			body:    `{"choices":[{"message":{"content":"最终答案","reasoning_content":"推理过程"}}],"usage":{}}`,
			want:    "最终答案",
			wantRaw: "最终答案",
		},
		{
			name:    "both empty",
			body:    `{"choices":[{"message":{"content":"","reasoning_content":""}}],"usage":{}}`,
			want:    "",
			wantRaw: "",
		},
		{
			name:    "content as text parts array",
			body:    `{"choices":[{"message":{"content":[{"type":"text","text":"第一段"},{"type":"text","text":"第二段"}]}}],"usage":{}}`,
			want:    "第一段第二段",
			wantRaw: "第一段第二段",
		},
		{
			name:    "null content",
			body:    `{"choices":[{"message":{"content":null,"reasoning_content":"兜底"}}],"usage":{}}`,
			want:    "兜底",
			wantRaw: "兜底",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/chat/completions" {
					t.Errorf("unexpected path %s", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			c, err := NewClient(Config{BaseURL: srv.URL, Model: "test-model"})
			if err != nil {
				t.Fatal(err)
			}
			got, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, 0.8, 100)
			if err != nil {
				t.Fatalf("Chat error: %v", err)
			}
			if got.Content != tc.want {
				t.Errorf("Content = %q, want %q", got.Content, tc.want)
			}
			if got.Raw != tc.wantRaw {
				t.Errorf("Raw = %q, want %q", got.Raw, tc.wantRaw)
			}
		})
	}
}

func TestNormalizeBaseURL(t *testing.T) {
	cases := []struct {
		in, want string
		wantErr  bool
	}{
		{in: "https://api.deepseek.com", want: "https://api.deepseek.com/v1"},
		{in: "https://api.deepseek.com/", want: "https://api.deepseek.com/v1"},
		{in: "https://api.openai.com/v1", want: "https://api.openai.com/v1"},
		{in: "https://api.openai.com/v1/", want: "https://api.openai.com/v1"},
		{in: "https://api.openai.com/v1/chat/completions", want: "https://api.openai.com/v1"},
		{in: "https://relay.example.com/openai/v1/chat/completions/", want: "https://relay.example.com/openai/v1"},
		{in: "http://127.0.0.1:11434", want: "http://127.0.0.1:11434/v1"},
		{
			in:   "https://example.azure.com/openai/deployments/d/chat/completions?api-version=2024-02-01",
			want: "https://example.azure.com/openai/deployments/d?api-version=2024-02-01",
		},
		{in: "", wantErr: true},
		{in: "ftp://example.com/v1", wantErr: true},
		{in: "not a url", wantErr: true},
	}
	for _, tc := range cases {
		got, err := normalizeBaseURL(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("normalizeBaseURL(%q) = %q, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("normalizeBaseURL(%q) error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("normalizeBaseURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestChatRetriesTransientErrorOnce(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"error":{"message":"upstream overloaded"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"message":{"content":"第二次成功"}}],"usage":{"prompt_tokens":2,"completion_tokens":2}}`)
	}))
	defer srv.Close()
	c, err := NewClient(Config{BaseURL: srv.URL, Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, 0.5, 50)
	if err != nil {
		t.Fatalf("Chat error: %v", err)
	}
	if got.Content != "第二次成功" || calls.Load() != 2 {
		t.Fatalf("content=%q calls=%d", got.Content, calls.Load())
	}
}

func TestChatErrorBodyMessageAndNoRetryOn401(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"Incorrect API key provided"}}`)
	}))
	defer srv.Close()
	c, err := NewClient(Config{BaseURL: srv.URL + "/v1", Model: "m", APIKey: "bad"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, 0.5, 50)
	if err == nil || !strings.Contains(err.Error(), "Incorrect API key provided") || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("401 should not be retried, calls=%d", calls.Load())
	}
}

func TestChatGivesUpAfterSecondTransientError(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{"error":{"message":"rate limited, 慢一点"}}`)
	}))
	defer srv.Close()
	c, err := NewClient(Config{BaseURL: srv.URL + "/v1", Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Chat(context.Background(), []Message{{Role: "user", Content: "hi"}}, 0.5, 50)
	if err == nil || !strings.Contains(err.Error(), "慢一点") {
		t.Fatalf("err = %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("429 should be tried twice, calls=%d", calls.Load())
	}
}

func TestClipRunesKeepsValidUTF8(t *testing.T) {
	s := strings.Repeat("鲸", 10)
	got := clipRunes(s, 4)
	if !strings.HasPrefix(got, "鲸鲸鲸鲸") || !strings.HasSuffix(got, "…") {
		t.Fatalf("clipRunes = %q", got)
	}
	if n := len([]rune(got)); n != 5 {
		t.Fatalf("clipRunes rune length = %d, want 5", n)
	}
}
