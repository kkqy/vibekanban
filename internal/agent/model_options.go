package agent

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
)

// ModelOptions 保存客户端特有的模型设置。空字段沿用下一层，主模型仍由 model 指定。
type ModelOptions struct {
	ReasoningEffort   string `json:"reasoningEffort,omitempty"`
	HaikuModel        string `json:"haikuModel,omitempty"`
	SonnetModel       string `json:"sonnetModel,omitempty"`
	OpusModel         string `json:"opusModel,omitempty"`
	SubagentModel     string `json:"subagentModel,omitempty"`
	FallbackModel     string `json:"fallbackModel,omitempty"`
	InvestigatorModel string `json:"investigatorModel,omitempty"`
	SmallModel        string `json:"smallModel,omitempty"`
}

func (o *ModelOptions) Validate(client string) error {
	for _, field := range []struct {
		client string
		value  *string
	}{
		{"codex", &o.ReasoningEffort},
		{"claude", &o.HaikuModel},
		{"claude", &o.SonnetModel},
		{"claude", &o.OpusModel},
		{"claude", &o.SubagentModel},
		{"claude", &o.FallbackModel},
		{"gemini", &o.InvestigatorModel},
		{"opencode", &o.SmallModel},
	} {
		*field.value = strings.TrimSpace(*field.value)
		if *field.value != "" && field.client != client {
			return fmt.Errorf("%s 的模型设置中包含 %s 专用选项", client, field.client)
		}
	}
	if !validEffort(o.ReasoningEffort) {
		return errors.New("请选择有效的推理强度")
	}
	return nil
}

func (o ModelOptions) WithDefaults(d ModelOptions) ModelOptions {
	return ModelOptions{
		ReasoningEffort:   cmp.Or(o.ReasoningEffort, d.ReasoningEffort),
		HaikuModel:        cmp.Or(o.HaikuModel, d.HaikuModel),
		SonnetModel:       cmp.Or(o.SonnetModel, d.SonnetModel),
		OpusModel:         cmp.Or(o.OpusModel, d.OpusModel),
		SubagentModel:     cmp.Or(o.SubagentModel, d.SubagentModel),
		FallbackModel:     cmp.Or(o.FallbackModel, d.FallbackModel),
		InvestigatorModel: cmp.Or(o.InvestigatorModel, d.InvestigatorModel),
		SmallModel:        cmp.Or(o.SmallModel, d.SmallModel),
	}
}

// EffectiveModelOptions 补全实际传给客户端的自动值，不改动会话和转接使用的显式设置。
func (s Connection) EffectiveModelOptions(client string) ModelOptions {
	options := s.ModelOptions
	switch client {
	case "codex":
		options.ReasoningEffort = cmp.Or(options.ReasoningEffort, s.ModelInfo.ReasoningEffort)
	case "claude":
		options.HaikuModel = cmp.Or(options.HaikuModel, s.ClaudeModels["haiku"])
		options.SonnetModel = cmp.Or(options.SonnetModel, s.ClaudeModels["sonnet"])
		options.OpusModel = cmp.Or(options.OpusModel, s.ClaudeModels["opus"])
	}
	return options
}
