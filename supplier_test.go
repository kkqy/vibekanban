package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
)

func TestSupplierSavedCatalogAndOverrides(t *testing.T) {
	c := newAPIClient(t)
	var calls atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" || r.Header.Get("Authorization") != "Bearer fixture-token" {
			t.Error("没有使用保存的地址或密钥")
		}
		list, err := c.board.Agents.Suppliers()
		if err != nil || len(list) != 1 || list[0].MissingKey {
			t.Error("查询模型时供应商与密钥尚未保存", err)
		}
		switch calls.Add(1) {
		case 1:
			io.WriteString(w, `{"data":[{"id":"gpt-4o"},{"id":"claude-sonnet-team"},{"id":"openai/gpt-5.3-codex","context_length":64000}]}`)
		case 2, 3:
			http.Error(w, "upstream error fixture-token", http.StatusUnauthorized)
		default:
			io.WriteString(w, `{"data":[{"id":"openai/gpt-5.3-codex","context_length":72000,"max_output_tokens":32768}]}`)
		}
	}))
	defer gateway.Close()

	input := bp.Values{"name": "共享接入", "baseUrl": gateway.URL + "/", "protocols": []string{"responses", "anthropic"},
		"apiKey": "fixture-token", "catalog": []agent.Model{{ID: "仅来自输入"}}}
	raw := request[json.RawMessage](c, "POST", "suppliers", input, 201)
	if bytes.Contains(raw, []byte("fixture-token")) || bytes.Contains(raw, []byte("apiKey")) {
		t.Fatal("供应商响应包含密钥")
	}
	var saved service.SupplierInfo
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.MissingKey || saved.KeyEnv == "" || len(saved.Catalog) != 3 || saved.RefreshError != "" ||
		saved.Clients["codex"].BaseURL != gateway.URL+"/v1" || saved.Clients["claude"].BaseURL != gateway.URL ||
		saved.Clients["codex"].Models[0] != "gpt-4o" || saved.Clients["claude"].Models[0] != "claude-sonnet-team" {
		t.Fatal("未按协议生成客户端选项或默认模型", saved)
	}
	model := saved.Catalog[2]
	if model.ContextWindow != 64000 || model.MaxOutputTokens == 0 || model.ReasoningEffort != "medium" {
		t.Fatal("网关参数应覆盖内置参数，缺失字段应补齐", model)
	}
	path := "suppliers/" + saved.ID
	delete(input, "apiKey")
	input["keyEnv"] = saved.KeyEnv
	input["name"] = "更新后的共享接入"
	edited := request[service.SupplierInfo](c, "PUT", path, input, 200)
	if edited.Name != input["name"] || edited.RefreshError == "" || strings.Contains(edited.RefreshError, "fixture-token") || len(edited.Catalog) != 3 {
		t.Fatal("保存后获取失败应说明结果并保留原目录", edited)
	}
	manual := bp.Values{"models": []bp.Values{{"id": model.ID, "contextWindow": 12345, "reasoning": false}, {"id": "local", "reasoningEffort": "max"}}}
	edited = request[service.SupplierInfo](c, "PUT", path+"/models", manual, 200)
	if calls.Load() != 2 || edited.Clients["codex"].Models[0] != "gpt-4o" {
		t.Fatal("修改手动参数不应刷新目录或更换默认模型")
	}
	checkSupplierViews(c)
	manual["defaultModel"] = model.ID
	request[any](c, "PUT", path+"/models", manual, 200)
	request[any](c, "POST", path+"/models/refresh", nil, 422)
	stored := request[[]service.SupplierInfo](c, "GET", "suppliers", nil, 200)[0]
	if len(stored.Catalog) != 4 || stored.DefaultModel != model.ID {
		t.Fatal("刷新失败后丢失设置", stored)
	}
	result := request[service.SupplierInfo](c, "POST", path+"/models/refresh", bp.Values{"baseUrl": gateway.URL + "/wrong"}, 200)
	m := result.Catalog[0]
	if len(result.Catalog) != 2 || result.Catalog[1].ID != "local" || result.Catalog[1].ReasoningEffort != "max" ||
		m.ContextWindow != 12345 || m.MaxOutputTokens != 32768 ||
		m.Reasoning == nil || *m.Reasoning || m.ReasoningEffort != "" || result.Clients["opencode"].Models[0] != model.ID {
		t.Fatal("手动配置被覆盖或目录未更新", result)
	}
	checkSupplierViews(c)
}

// 同时核对客户端默认模型、转接方向及由发现和手工配置合并的目录。
func checkSupplierViews(c apiClient) {
	c.t.Helper()
	list := request[[]bp.Values](c, "GET", "suppliers", nil, 200)
	for _, item := range list {
		detail := request[bp.Values](c, "GET", "suppliers/"+item["id"].(string), nil, 200)
		if !reflect.DeepEqual(detail, item) {
			c.t.Fatal("供应商详情与完整列表不一致", item["name"])
		}
		delete(item, "catalog")
		delete(item, "models")
	}
	if summary := request[[]bp.Values](c, "GET", "suppliers?summary=true", nil, 200); !reflect.DeepEqual(summary, list) {
		c.t.Fatal("摘要除模型目录外应与完整列表一致", summary, list)
	}
}

func TestModelOptionsForClient(t *testing.T) {
	c := newAPIClient(t)
	v := bp.Values{"provider": "codex", "model": "", "instructions": "", "mcpIds": []string{}, "skillIds": []string{}}
	params := bp.Values{"name": "开发", "value": v}
	for _, invalid := range []any{"high", bp.Values{"reasoningEffort": 2}, bp.Values{"reasoningEffort": "invalid"}, bp.Values{"haikuModel": "other"}} {
		v["modelOptions"] = invalid
		request[any](c, "POST", "profiles", params, 422)
	}
	v["modelOptions"] = bp.Values{"reasoningEffort": " ultra "}
	p := request[service.Profile](c, "POST", "profiles", params, 201)
	if p.Value["modelOptions"].(bp.Values)["reasoningEffort"] != "ultra" {
		t.Fatal(p)
	}
	v["provider"] = "claude"
	request[any](c, "PUT", "profiles/"+p.ID, params, 422)
	v["modelOptions"] = bp.Values{}
	p = request[service.Profile](c, "PUT", "profiles/"+p.ID, params, 200)
	if _, ok := p.Value["modelOptions"]; ok {
		t.Fatal("清空后应与旧配置一致", p)
	}
}

func TestBatchApplySupplier(t *testing.T) {
	c := newAPIClient(t)
	t.Setenv("PENDING_KEY", "")
	sup := request[service.SupplierInfo](c, "POST", "suppliers", bp.Values{
		"name": "统一", "keyEnv": "PENDING_KEY", "baseUrl": "https://example.test", "protocols": []string{"responses", "anthropic"},
		"defaultModel": "team", "overrides": bp.Values{"claude": bp.Values{"protocol": "anthropic", "baseUrl": "https://example.test/claude", "models": []string{"assist"}}},
	}, 201)
	if !sup.MissingKey || len(sup.Catalog) != 2 || sup.Clients["claude"].Models[0] != "assist" || sup.Clients["codex"].Models[0] != "team" {
		t.Fatal("自定义模型与客户端例外未保留", sup)
	}
	checkSupplierViews(c)
	create := func(client string) service.Profile {
		v := bp.Values{"provider": client, "model": "old", "instructions": "保留指令", "mcpIds": []string{}, "skillIds": []string{}, "mcpOnly": true, "launchId": "native"}
		return request[service.Profile](c, "POST", "profiles", bp.Values{"name": client, "value": v}, 201)
	}
	codex, gemini := create("codex"), create("gemini")
	path := "suppliers/" + sup.ID + "/apply"
	targets := bp.Values{"clients": []string{"codex", "claude"}, "profiles": []string{codex.ID, "missing-profile"}}
	get := func() bp.Values { return request[[]service.Profile](c, "GET", "profiles", nil, 200)[0].Value }
	checkDefaults := func(want string) {
		t.Helper()
		for _, p := range request[[]bp.Values](c, "GET", "providers", nil, 200) {
			if (p["id"] == "codex" || p["id"] == "claude") && p["defaultSupplierId"] != want {
				t.Fatal("客户端默认值与批量操作结果不符", p)
			}
		}
	}
	request[any](c, "POST", path, targets, 404)
	checkDefaults("")
	if get()["supplierId"] == sup.ID {
		t.Fatal("部分失败仍更改了代理配置")
	}
	targets["profiles"] = []string{codex.ID, gemini.ID}
	request[any](c, "POST", path, targets, 200)
	checkDefaults(sup.ID)
	profiles := request[[]service.Profile](c, "GET", "profiles", nil, 200)
	if profiles[1].Value["supplierId"] != sup.ID || sup.Clients["gemini"].ClientProtocol != "gemini" || sup.Clients["gemini"].Protocol != "responses" {
		t.Fatal("需要转接的客户端应能应用统一供应商")
	}
	if v := get(); v["supplierId"] != sup.ID || v["model"] != "old" || v["instructions"] != "保留指令" || v["mcpOnly"] != true || v["launchId"] != "native" {
		t.Fatal("切换供应商覆盖了代理配置", v)
	}
	for _, model := range []string{"team", ""} {
		targets["model"] = model
		request[any](c, "POST", path, targets, 200)
		if get()["model"] != model {
			t.Fatal("统一指定模型或恢复默认失败")
		}
	}
}
