package agent

import (
	"slices"
	"testing"
)

func TestSupplierProtocolSelection(t *testing.T) {
	s := Supplier{
		Name: "团队", BaseURL: "https://gateway.test", Protocols: []string{"anthropic", "gemini", "openai"}, Auth: "bearer",
		Catalog: []Model{{ID: "gpt-4o"}, {ID: "claude-sonnet-team"}, {ID: "gemini-pro"}},
		Overrides: map[string]Endpoint{
			"codex":    {Protocol: "anthropic", BaseURL: "https://code.test/api", ClientProtocol: "gemini"},
			"opencode": {Protocol: "openai", ClientProtocol: "responses"},
		},
	}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	for client, ep := range s.Overrides {
		if ep.ClientProtocol != "" {
			t.Fatalf("%s 保存了输入的转接协议", client)
		}
	}
	for _, tc := range []struct {
		client, from, protocol, address, auth, model string
	}{
		{"codex", "responses", "anthropic", "https://code.test/api/v1", "bearer", "claude-sonnet-team"},
		{"claude", "", "anthropic", "https://gateway.test", "bearer", "claude-sonnet-team"},
		{"gemini", "", "gemini", "https://gateway.test", "", "gemini-pro"},
		{"opencode", "", "openai", "https://gateway.test/v1", "", "gpt-4o"},
	} {
		c, err := s.ForClient(tc.client, "", ModelOptions{})
		if err != nil || c.ClientProtocol != tc.from || c.Protocol != tc.protocol || c.BaseURL != tc.address ||
			c.Auth != tc.auth || !slices.Equal(c.Models, []string{tc.model}) || c.ModelInfo.ID != tc.model {
			t.Errorf("%s 选择了错误的接口或模型 %+v, %v", tc.client, c, err)
		}
	}
	s.Protocols = append(s.Protocols, "responses")
	if s.Validate() == nil {
		t.Fatal("已支持原生协议时不能通过例外设置强制转接")
	}
}

func TestSupplierRelayModelAndAddress(t *testing.T) {
	s := Supplier{Name: "团队", BaseURL: "https://gateway.test/v1", Protocols: []string{"gemini"}}
	c, err := s.ForClient("claude", "", ModelOptions{})
	if err != nil || c.ClientProtocol != "anthropic" || c.Protocol != "gemini" || c.BaseURL != "https://gateway.test/v1beta" || len(c.Models) != 0 {
		t.Fatalf("等待启动时指定模型的接口错误 %+v, %v", c, err)
	}
	s.Protocols = []string{"openai"}
	s.DefaultModel = "team"
	s.Catalog = []Model{{ID: "claude-sonnet-team"}}
	s.Overrides = map[string]Endpoint{"claude": {Protocol: "openai", Models: []string{"assistant"}}}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	c, err = s.ForClient("claude", "", ModelOptions{})
	if err != nil || c.ClientProtocol != "anthropic" || c.Protocol != "openai" || c.ModelInfo.ID != "assistant" ||
		c.ClaudeModels["sonnet"] != "assistant" || c.Auth != "" {
		t.Fatalf("转接应使用上游认证和客户端指定的模型 %+v, %v", c, err)
	}
}

func TestLegacySupplierStaysNative(t *testing.T) {
	s := Supplier{Name: "旧配置", Clients: map[string]Endpoint{
		"codex": {Protocol: "responses", BaseURL: "https://gateway.test/custom", ClientProtocol: "anthropic"},
	}}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	ep := s.Endpoints()
	if len(ep) != 1 || ep["codex"].ClientProtocol != "" || ep["codex"].BaseURL != "https://gateway.test/custom" {
		t.Fatalf("旧版配置只能使用原有接口 %+v", ep)
	}
	if _, err := s.ForClient("claude", "", ModelOptions{}); err == nil {
		t.Fatal("旧版配置不能自动转接")
	}
}
