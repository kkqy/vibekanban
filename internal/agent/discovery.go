package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// 只解析各协议的模型目录，不向模型提交提示词。
type listedModel struct {
	ID              string                          `json:"id"`
	Slug            string                          `json:"slug"`
	Name            string                          `json:"name"`
	DisplayName     string                          `json:"displayName"`
	Label           string                          `json:"display_name"`
	ContextWindow   int64                           `json:"context_window"`
	ContextSize     int64                           `json:"contextWindow"`
	ContextLength   int64                           `json:"context_length"`
	MaxInputTokens  int64                           `json:"max_input_tokens"`
	MaxOutputTokens int64                           `json:"max_output_tokens"`
	OutputSize      int64                           `json:"maxOutputTokens"`
	MaxTokens       int64                           `json:"max_tokens"`
	InputLimit      int64                           `json:"inputTokenLimit"`
	OutputLimit     int64                           `json:"outputTokenLimit"`
	Reasoning       *bool                           `json:"reasoning"`
	Effort          string                          `json:"reasoning_effort"`
	Thinking        *bool                           `json:"thinking"`
	Methods         []string                        `json:"supportedGenerationMethods"`
	EndpointTypes   []string                        `json:"supported_endpoint_types"`
	Parameters      []string                        `json:"supported_parameters"`
	Limit           struct{ Context, Output int64 } `json:"limit"`
	TopProvider     struct {
		Output int64 `json:"max_completion_tokens"`
	} `json:"top_provider"`
	Capabilities struct {
		Thinking struct {
			Supported *bool `json:"supported"`
		} `json:"thinking"`
	} `json:"capabilities"`
}

func (v listedModel) model(protocol string) Model {
	if len(v.Methods) != 0 && !slices.Contains(v.Methods, "generateContent") {
		return Model{}
	}
	if len(v.EndpointTypes) > 0 && slices.Contains([]string{"image-generation", "openai-video", "embeddings", "jina-rerank"}, v.EndpointTypes[0]) {
		return Model{}
	}
	id := strings.TrimSpace(cmp.Or(v.ID, v.Slug))
	if id == "" && (protocol == "gemini" || strings.HasPrefix(v.Name, "models/")) {
		id = strings.TrimSpace(strings.TrimPrefix(v.Name, "models/"))
	}
	short := strings.ToLower(id[strings.LastIndexByte(id, '/')+1:])
	for _, prefix := range []string{"text-embedding-", "gemini-embedding-", "dall-e-", "whisper-", "tts-", "gpt-image-", "gpt-realtime", "gpt-audio", "sora-", "omni-moderation-"} {
		if strings.HasPrefix(short, prefix) {
			return Model{}
		}
	}
	if strings.HasPrefix(short, "gpt-") && (strings.Contains(short, "-tts") || strings.Contains(short, "-transcribe") || strings.Contains(short, "-realtime")) {
		return Model{}
	}
	name := cmp.Or(v.DisplayName, v.Label, v.Name)
	if name == id || name == "models/"+id {
		name = ""
	}
	reasoning := cmp.Or(v.Reasoning, v.Thinking, v.Capabilities.Thinking.Supported)
	if !validEffort(v.Effort) {
		v.Effort = ""
	}
	if reasoning == nil && (v.Effort != "" || slices.Contains(v.Parameters, "reasoning") || slices.Contains(v.Parameters, "reasoning_effort")) {
		yes := true
		reasoning = &yes
	}
	return Model{ID: id, Name: name, Reasoning: reasoning, ReasoningEffort: v.Effort,
		ContextWindow:   cmp.Or(v.ContextWindow, v.ContextSize, v.ContextLength, v.MaxInputTokens, v.InputLimit, v.Limit.Context),
		MaxOutputTokens: cmp.Or(v.MaxOutputTokens, v.OutputSize, v.MaxTokens, v.OutputLimit, v.Limit.Output, v.TopProvider.Output)}
}

// FetchModels 完整获取目录后，记录 OpenAI 兼容协议实际采用的版本路径。
func (s *Supplier) FetchModels(ctx context.Context, keys Keys) ([]Model, error) {
	if s.BaseURL == "" {
		return nil, errors.New("请先编辑并保存统一接口地址")
	}
	key := keys.Lookup(s.KeyEnv)
	if s.KeyEnv != "" && key == "" {
		return nil, fmt.Errorf("请先配置密钥 %s", s.KeyEnv)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	protocol := s.Protocols[0]
	// 每次刷新先试常规路径，用户明确指定 /v1 时不再追加版本。
	openAI := protocol == "openai" || protocol == "responses"
	fallback := false
	list := serviceURL(s.BaseURL, protocol, "opencode", false) + "/models"
	address := list
	seen := map[string]bool{}
	var models []Model
	remaining := int64(4 << 20)
	for {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return nil, errors.New("请检查供应商接口地址")
		}
		req.Header.Set("Accept", "application/json")
		if protocol == "anthropic" {
			req.Header.Set("anthropic-version", "2023-06-01")
		}
		if key != "" {
			switch {
			case protocol == "gemini":
				req.Header.Set("x-goog-api-key", key)
			case protocol == "anthropic" && s.Auth != "bearer":
				req.Header.Set("x-api-key", key)
			default:
				req.Header.Set("Authorization", "Bearer "+key)
			}
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, errors.New("获取模型失败，请检查网络和供应商地址")
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			switch res.StatusCode {
			case http.StatusUnauthorized, http.StatusForbidden:
				return nil, errors.New("供应商拒绝访问，请检查密钥、认证方式和权限")
			case http.StatusNotFound, http.StatusMethodNotAllowed:
				if openAI && !fallback && !strings.HasSuffix(s.BaseURL, "/v1") && address == list {
					fallback = true
					list = serviceURL(s.BaseURL, protocol, "opencode", true) + "/models"
					address = list
					continue
				}
				return nil, errors.New("供应商未提供模型列表，请核对接口地址或手动添加模型")
			}
			return nil, fmt.Errorf("获取模型失败，供应商返回 HTTP %d", res.StatusCode)
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, remaining+1))
		res.Body.Close()
		remaining -= int64(len(raw))
		if remaining < 0 {
			return nil, errors.New("模型列表超过 4 MiB，请手动添加模型")
		}
		var page struct {
			Data          []listedModel `json:"data"`
			Models        []listedModel `json:"models"`
			HasMore       bool          `json:"has_more"`
			LastID        string        `json:"last_id"`
			NextPageToken string        `json:"nextPageToken"`
		}
		if err != nil || json.Unmarshal(raw, &page) != nil {
			return nil, errors.New("无法读取模型列表，请检查接口地址和所选协议")
		}
		for _, entry := range append(page.Data, page.Models...) {
			m := entry.model(protocol)
			if m.ID != "" && !seen[m.ID] {
				models = append(models, m)
				seen[m.ID] = true
			}
		}
		query := url.Values{}
		switch {
		case page.NextPageToken != "":
			query.Set("pageToken", page.NextPageToken)
		case page.HasMore && page.LastID != "":
			name := "after"
			if protocol == "anthropic" {
				name = "after_id"
			}
			query.Set(name, page.LastID)
		default:
			if len(models) == 0 {
				return nil, errors.New("未找到可用的对话模型，请核对密钥权限或手动添加模型")
			}
			if openAI {
				s.OpenAIFallback = fallback
			}
			return models, nil
		}
		next := list + "?" + query.Encode()
		if next == address {
			return nil, errors.New("供应商返回了重复的分页标识，请检查接口地址")
		}
		address = next
	}
}
