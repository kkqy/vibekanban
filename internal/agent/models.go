package agent

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Model 的空值表示沿用供应商或客户端设置。明确的 false 和未报告推理能力不同。
type Model struct {
	ID              string `json:"id"`
	Name            string `json:"name,omitempty"`
	ContextWindow   int64  `json:"contextWindow,omitzero"`
	MaxOutputTokens int64  `json:"maxOutputTokens,omitzero"`
	Reasoning       *bool  `json:"reasoning,omitempty"`
	ReasoningEffort string `json:"reasoningEffort,omitempty"`
}

// 由 tools/model-catalog.mjs 从 models.dev 生成，许可见 web/vendor/models-dev.LICENSE.txt。
//
//go:embed model_catalog.json
var modelCatalog []byte

var knownModels = func() map[string]Model {
	var models map[string]Model
	if err := json.Unmarshal(modelCatalog, &models); err != nil {
		panic(err)
	}
	return models
}()

func (m *Model) fill(defaults Model) {
	m.Name = cmp.Or(m.Name, defaults.Name)
	m.ContextWindow = cmp.Or(m.ContextWindow, defaults.ContextWindow)
	m.MaxOutputTokens = cmp.Or(m.MaxOutputTokens, defaults.MaxOutputTokens)
	if m.Reasoning == nil {
		m.Reasoning = defaults.Reasoning
	}
	if m.Reasoning != nil && !*m.Reasoning {
		m.ReasoningEffort = ""
	} else {
		m.ReasoningEffort = cmp.Or(m.ReasoningEffort, defaults.ReasoningEffort)
	}
}

func (m *Model) complete() {
	defaults, ok := knownModels[m.ID]
	if !ok {
		// 兼容网关给官方模型加的供应商前缀，保留请求时的原始标识。
		if _, id, found := strings.Cut(m.ID, "/"); found {
			defaults = knownModels[id]
		}
	}
	m.fill(defaults)
}

func validEffort(value string) bool {
	return slices.Contains([]string{"", "minimal", "low", "medium", "high", "xhigh"}, value)
}

func (s *Supplier) validateModels() error {
	seen := map[string]bool{}
	for i := range s.Models {
		m := &s.Models[i]
		m.ID, m.Name = strings.TrimSpace(m.ID), strings.TrimSpace(m.Name)
		if m.ID == "" || seen[m.ID] {
			return errors.New("模型标识不能为空或重复")
		}
		seen[m.ID] = true
		if m.ContextWindow < 0 || m.MaxOutputTokens < 0 {
			return errors.New("模型的上下文窗口和最大输出不能为负数")
		}
		if !validEffort(m.ReasoningEffort) {
			return errors.New("请选择有效的推理强度")
		}
	}
	return nil
}

// 手工参数优先于网关返回值，最后才用内置参数。远端没有列出的自定义模型也可选用。
func (s Supplier) AvailableModels() []Model {
	catalog := make([]Model, 0, len(s.Models)+len(s.Catalog))
	byID := make(map[string]int, cap(catalog))
	for _, m := range s.Catalog {
		byID[m.ID] = len(catalog)
		catalog = append(catalog, m)
	}
	for _, m := range s.Models {
		if i, ok := byID[m.ID]; ok {
			m.fill(catalog[i])
			catalog[i] = m
		} else {
			byID[m.ID] = len(catalog)
			catalog = append(catalog, m)
		}
	}
	// 手填的默认模型可能不在服务端返回的目录内。
	add := func(id string) {
		if _, ok := byID[id]; !ok && id != "" {
			byID[id] = len(catalog)
			catalog = append(catalog, Model{ID: id})
		}
	}
	add(s.DefaultModel)
	for _, client := range clients {
		for _, id := range s.Overrides[client.id].Models {
			add(id)
		}
	}
	for i := range catalog {
		catalog[i].complete()
	}
	return catalog
}

func preferredModel(models []Model, protocol string) string {
	if len(models) == 0 {
		return ""
	}
	var prefixes []string
	switch protocol {
	case "responses", "openai":
		prefixes = []string{"gpt-", "o3", "o4"}
	case "anthropic":
		prefixes = []string{"claude-sonnet", "claude-opus", "claude-"}
	case "gemini":
		prefixes = []string{"gemini-"}
	}
	for _, prefix := range prefixes {
		for _, m := range models {
			id := strings.ToLower(m.ID)
			if strings.HasPrefix(id, prefix) || strings.Contains(id, "/"+prefix) {
				return m.ID
			}
		}
	}
	return models[0].ID
}
