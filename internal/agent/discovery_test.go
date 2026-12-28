package agent

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestFetchSupplierModels(t *testing.T) {
	for _, tc := range []struct {
		protocol, auth, header, value  string
		base, path, first, query, next string
	}{
		{"responses", "", "Authorization", "Bearer test", "", "/v1/models",
			`{"data":[{"id":"text-embedding-3-small"},{"id":"openai/gpt-4o-transcribe"},{"name":"非模型显示名称"},{"id":"team","context_length":65536,"top_provider":{"max_completion_tokens":4096},"supported_parameters":["reasoning"]}],"has_more":true,"last_id":"team"}`,
			"after=team", `{"data":[{"id":"team"},{"id":"second"}]}`},
		{"anthropic", "", "x-api-key", "test", "/proxy/v1", "/proxy/v1/models",
			`{"data":[{"id":"team","max_input_tokens":65536,"max_tokens":4096,"capabilities":{"thinking":{"supported":true}}}],"has_more":true,"last_id":"team"}`,
			"after_id=team", `{"data":[{"id":"second"}]}`},
		{"anthropic", "bearer", "Authorization", "Bearer test", "", "/v1/models",
			`{"data":[{"id":"team","contextWindow":65536,"maxOutputTokens":4096,"reasoning_effort":"high"},{"id":"second"}]}`, "", ""},
		{"gemini", "", "x-goog-api-key", "test", "/v1beta", "/v1beta/models",
			`{"models":[{"name":"models/vector","supportedGenerationMethods":["embedContent"]},{"name":"models/team","inputTokenLimit":65536,"outputTokenLimit":4096,"thinking":true,"supportedGenerationMethods":["generateContent"]}],"nextPageToken":"more +/"}`,
			"pageToken=more+%2B%2F", `{"models":[{"name":"models/second"}]}`},
	} {
		t.Run(tc.protocol+tc.auth, func(t *testing.T) {
			gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.Path != tc.path || r.Header.Get(tc.header) != tc.value {
					t.Errorf("模型目录请求的路径或凭据不正确 %s %s", r.Method, r.URL)
				}
				if tc.protocol == "anthropic" && r.Header.Get("anthropic-version") != "2023-06-01" {
					t.Error("缺少 Anthropic 版本")
				}
				if r.URL.RawQuery == "" {
					io.WriteString(w, tc.first)
				} else if r.URL.RawQuery == tc.query {
					io.WriteString(w, tc.next)
				} else {
					t.Errorf("分页参数不正确 %s", r.URL.RawQuery)
				}
			}))
			defer gateway.Close()
			s := Supplier{BaseURL: gateway.URL + tc.base, Protocols: []string{tc.protocol}, KeyEnv: "TEAM", Auth: tc.auth}
			models, err := s.FetchModels(t.Context(), Keys{"TEAM": "test"})
			if err != nil || len(models) != 2 || models[0].ID != "team" || models[1].ID != "second" {
				t.Fatal("目录分页、过滤或去重出错", models, err)
			}
			m := models[0]
			if m.ContextWindow != 65536 || m.MaxOutputTokens != 4096 || m.Reasoning == nil || !*m.Reasoning {
				t.Fatal("未提取模型参数", m)
			}
		})
	}
}

func TestModelDiscoveryBoundaries(t *testing.T) {
	var redirected atomic.Bool
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect/models":
			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
		case "/other":
			redirected.Store(true)
		case "/bad/models":
			http.Error(w, "upstream secret", 403)
		case "/large/models":
			if r.URL.RawQuery == "" {
				fmt.Fprintf(w, `{"data":[{"id":"one"}],"last_id":"one","has_more":true}%s`, strings.Repeat(" ", 2<<20))
			} else {
				fmt.Fprintf(w, `{"data":[{"id":"two"}]}%s`, strings.Repeat(" ", 2<<20))
			}
		}
	}))
	defer gateway.Close()
	for path, want := range map[string]string{"redirect": "307", "bad": "拒绝访问", "large": "4 MiB"} {
		s := Supplier{BaseURL: gateway.URL + "/" + path, Protocols: []string{"openai"}, KeyEnv: "TEAM"}
		got, err := s.FetchModels(t.Context(), Keys{"TEAM": "secret"})
		if len(got) != 0 || err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("未正确处理 %s，返回 %v 和 %v", path, got, err)
		}
	}
	if redirected.Load() {
		t.Fatal("自动获取模型时跟随了重定向")
	}
}
