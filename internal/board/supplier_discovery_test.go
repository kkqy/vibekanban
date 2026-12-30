package board

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

func TestGeminiInvestigatorNeedsSupplier(t *testing.T) {
	b, _ := openBoard(t, 1)
	s := must(b.Agents.SaveSupplier("", agent.Supplier{Name: "团队", BaseURL: "https://team.example", Protocols: []string{"openai"}}))
	options := agent.ModelOptions{InvestigatorModel: "investigate"}
	native := must(service.Connection(b.db, "gemini", "native", "main", options))
	relay := must(service.Connection(b.db, "gemini", s.ID, "main", options))
	if native.ModelOptions.InvestigatorModel != "" || relay.ModelOptions != options || relay.ClientProtocol != "gemini" {
		t.Fatal(native, relay)
	}
}

func TestSupplierDiscoveryPath(t *testing.T) {
	for _, tc := range []struct{ name, base, normal, fallback string }{
		{"自定义前缀", "/proxy", "/proxy", "/proxy/v1"},
		{"根地址", "", "/v1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var canonical atomic.Bool
			gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == tc.normal+"/models" && !canonical.Load() {
					http.NotFound(w, r)
					return
				}
				if r.URL.Path != tc.fallback+"/models" && r.URL.Path != tc.normal+"/models" {
					t.Errorf("请求了意外路径 %s", r.URL)
				}
				fmt.Fprint(w, `{"data":[{"id":"team"}]}`)
			}))
			defer gateway.Close()
			b, runner := openBoard(t, 1)
			s := agent.Supplier{Name: "共享服务", BaseURL: gateway.URL + tc.base, Protocols: []string{"openai", "responses"},
				Overrides:      map[string]agent.Endpoint{"gemini": {Protocol: "openai", BaseURL: gateway.URL + "/separate"}},
				OpenAIFallback: true}
			saved := must(b.Agents.SaveSupplier("", s))
			if saved.OpenAIFallback || saved.Clients["codex"].BaseURL != gateway.URL+tc.normal {
				t.Fatal("不能由保存请求指定目录回退状态")
			}
			must(b.Agents.RefreshSupplierModels(t.Context(), saved.ID))
			s.OpenAIFallback = false
			if saved = must(b.Agents.SaveSupplier(saved.ID, s)); saved.BaseURL != s.BaseURL || !saved.OpenAIFallback {
				t.Fatal("保存同一地址时应保留目录确认的路径")
			}
			if err := b.Close(); err != nil {
				t.Fatal(err)
			}
			restarted := must(Open(t.Context(), b.dataDir, runner))
			defer restarted.Close()
			for _, client := range []string{"codex", "claude", "gemini", "opencode"} {
				conn := must(service.Connection(restarted.db, client, saved.ID, "", agent.ModelOptions{}))
				want := tc.fallback
				if client == "gemini" {
					want = "/separate"
				}
				if conn.BaseURL != gateway.URL+want || conn.ModelInfo.ID != "team" {
					t.Errorf("%s 重启后使用了错误的地址或模型 %+v", client, conn)
				}
			}
			canonical.Store(true)
			fresh := must(restarted.Agents.RefreshSupplierModels(t.Context(), saved.ID))
			if fresh.OpenAIFallback || fresh.Clients["claude"].BaseURL != gateway.URL+tc.normal {
				t.Fatal("常规路径恢复后应重新使用常规路径")
			}
		})
	}
}
