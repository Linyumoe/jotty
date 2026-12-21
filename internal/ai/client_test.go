package ai

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/chat/completions" {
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
