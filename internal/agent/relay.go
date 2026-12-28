package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent/wire"
)

type relay struct {
	baseURL string
	token   string
	close   func()
}

// 每次运行只开放当前客户端的生成接口。命令退出和任务取消都会关闭监听与进行中的请求。
func startRelay(ctx context.Context, s Connection, model, key string) (*relay, error) {
	if model == "" {
		return nil, fmt.Errorf("请为供应商「%s」指定转接时使用的模型", s.Name)
	}
	token := rand.Text()
	var pattern, header, credential string
	switch s.ClientProtocol {
	case "responses":
		pattern, header, credential = "POST /v1/responses", "Authorization", "Bearer "+token
	case "anthropic":
		pattern, header, credential = "POST /v1/messages", "x-api-key", token
	case "gemini":
		pattern, header, credential = "POST /v1beta/models/{action...}", "x-goog-api-key", token
	default:
		return nil, errors.New("不支持此客户端的转接协议")
	}
	mux := http.NewServeMux()
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(header) != credential {
			relayError(w, http.StatusUnauthorized, "本机转接凭据无效")
			return
		}
		forward(w, r, s, model, key)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("启动本机转接失败：%w", err)
	}
	server := &http.Server{Handler: mux, BaseContext: func(net.Listener) context.Context { return ctx }}
	go server.Serve(ln)
	stop := context.AfterFunc(ctx, func() { server.Close() })
	base := "http://" + ln.Addr().String()
	if s.ClientProtocol == "responses" {
		base += "/v1"
	}
	return &relay{base, token, func() {
		stop()
		server.Close()
	}}, nil
}

func relayError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.MarshalWrite(w, map[string]any{"error": map[string]string{"message": message}})
}

func forward(w http.ResponseWriter, r *http.Request, s Connection, model, key string) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		relayError(w, http.StatusBadRequest, "无法读取客户端请求")
		return
	}
	var options struct {
		Stream bool `json:"stream"`
	}
	if s.ClientProtocol == "gemini" {
		// Gemini 的模型名可能带有供应商前缀和斜线。这里只取操作名，不使用传入路径构造上游地址。
		action := r.PathValue("action")
		switch {
		case strings.HasSuffix(action, ":streamGenerateContent"):
			options.Stream = true
		case !strings.HasSuffix(action, ":generateContent"):
			relayError(w, http.StatusNotFound, "本机转接不支持此操作")
			return
		}
	} else if json.Unmarshal(body, &options) != nil {
		relayError(w, http.StatusBadRequest, "无法解析客户端请求")
		return
	}
	exchange, err := wire.Convert(s.ClientProtocol, s.Protocol, model, options.Stream, body)
	if err != nil {
		relayError(w, http.StatusBadRequest, err.Error())
		return
	}
	// 只使用保存的供应商、选定模型及协议要求的请求头，不转发客户端的地址、查询参数和凭据。
	address := s.BaseURL
	auth := "Authorization"
	switch s.Protocol {
	case "openai":
		address += "/chat/completions"
	case "responses":
		address += "/responses"
	case "anthropic":
		address += "/messages"
		if s.Auth != "bearer" {
			auth = "x-api-key"
		}
	case "gemini":
		auth = "x-goog-api-key"
		address += "/models/" + url.PathEscape(strings.TrimPrefix(model, "models/"))
		if options.Stream {
			address += ":streamGenerateContent?alt=sse"
		} else {
			address += ":generateContent"
		}
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, address, bytes.NewReader(exchange.Body))
	if err != nil {
		relayError(w, http.StatusBadGateway, "请检查供应商接口地址")
		return
	}
	mime := "application/json"
	if options.Stream {
		mime = "text/event-stream"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", mime)
	if s.Protocol == "anthropic" {
		req.Header.Set("anthropic-version", "2023-06-01")
	}
	if key != "" {
		if auth == "Authorization" {
			key = "Bearer " + key
		}
		req.Header.Set(auth, key)
	}
	// RoundTrip 只执行一次 HTTP 交换，不跟随重定向。
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		relayError(w, http.StatusBadGateway, "无法连接供应商，请检查接口地址和网络")
		return
	}
	defer res.Body.Close()
	if res.StatusCode/100 == 3 {
		relayError(w, http.StatusBadGateway, "供应商要求重定向，请改用最终接口地址")
		return
	}
	if res.StatusCode >= 400 {
		relayError(w, res.StatusCode, fmt.Sprintf("供应商返回 HTTP %d，请检查接口、模型和密钥权限", res.StatusCode))
		return
	}
	w.Header().Set("Content-Type", mime)
	if err := exchange.Reply(r.Context(), w, res.Body); err != nil {
		if options.Stream {
			// 已经发送的事件无法撤回，断开连接以免客户端将部分回复当作完整结果。
			panic(http.ErrAbortHandler)
		}
		relayError(w, http.StatusBadGateway, "无法读取供应商回复，请检查接口协议")
	}
}
