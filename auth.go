package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
)

// 看板和本机的网页预览都必须是回环直连。代理转发的请求走远程鉴权。
func directLoopback(r *http.Request) bool {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !peer.Addr().IsLoopback() {
		return false
	}
	for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-IP", "X-Forwarded-Proto"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	return true
}

func isLocal(r *http.Request) bool {
	if !directLoopback(r) {
		return false
	}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = strings.Trim(r.Host, "[]")
	}
	ip, _ := netip.ParseAddr(host)
	return strings.EqualFold(host, "localhost") || ip.IsLoopback()
}

const sessionCookie = "vk_session"

type logoutKey struct{}

func authenticate(cfg config, mux *http.ServeMux) http.Handler {
	// 每个浏览器会话对应一个退出通知。服务重启后旧 Cookie 自然失效。
	var sessions sync.Map // 会话标识 → chan struct{}
	revoke := func(r *http.Request) {
		if cookie, err := r.Cookie(sessionCookie); err == nil {
			if done, ok := sessions.LoadAndDelete(cookie.Value); ok {
				close(done.(chan struct{}))
			}
		}
	}
	setCookie := func(w http.ResponseWriter, r *http.Request, id string) {
		cookie := &http.Cookie{
			Name: sessionCookie, Value: id, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
			Secure: r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"),
		}
		if id == "" {
			cookie.MaxAge = -1
		}
		http.SetCookie(w, cookie)
	}
	deny := func(w http.ResponseWriter, status int, code, message string) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]string{"code": code, "error": message})
	}

	mux.HandleFunc("GET /api/v1/auth/session", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		local := isLocal(r)
		user := ""
		if !local {
			user = cfg.User
		}
		json.NewEncoder(w).Encode(map[string]any{"local": local, "username": user})
	})
	mux.HandleFunc("POST /api/v1/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if !isLocal(r) {
			var credentials struct{ Username, Password string }
			if err := json.NewDecoder(r.Body).Decode(&credentials); err != nil {
				deny(w, http.StatusBadRequest, "bad_request", "请提交用户名和密码。")
				return
			}
			if credentials.Username != cfg.User || credentials.Password != cfg.Password {
				deny(w, http.StatusUnauthorized, "invalid_credentials", "用户名或密码不正确，请重试。")
				return
			}
			revoke(r)
			id := rand.Text()
			sessions.Store(id, make(chan struct{}))
			setCookie(w, r, id)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/v1/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if !isLocal(r) {
			revoke(r)
			setCookie(w, r, "")
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /login.html", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})

	// 远程访客只能读取登录页及其资源，所有业务路由均需先通过会话校验。
	guest := http.NewServeMux()
	guest.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFileFS(w, r, webFiles, "web/login.html")
	})
	for _, pattern := range []string{
		"GET /index.html", "GET /login.html", "GET /logo.svg", "GET /style.css",
		"GET /login.css", "GET /login.js", "GET /icons.js", "POST /api/v1/auth/login",
	} {
		guest.Handle(pattern, mux)
	}
	guest.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		deny(w, http.StatusUnauthorized, "login_required", "请登录后继续操作。")
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if isLocal(r) {
			mux.ServeHTTP(w, r)
			return
		}
		if cfg.User == "" || cfg.Password == "" {
			http.Error(w, "未开放远程访问，请在服务器上配置 VK_USERNAME 和 VK_PASSWORD。", http.StatusForbidden)
			return
		}
		if cookie, err := r.Cookie(sessionCookie); err == nil {
			if done, ok := sessions.Load(cookie.Value); ok {
				mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), logoutKey{}, done)))
				return
			}
		}
		guest.ServeHTTP(w, r)
	})
}
