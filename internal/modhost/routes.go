package modhost

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type Endpoint func(*http.Request) (any, error)
type Route func(pattern string, status int, fn Endpoint)

type Malformed struct{ Err error }

func (m Malformed) Error() string { return m.Err.Error() }

func Body[T any](fn func(*http.Request, T) (any, error)) Endpoint {
	return func(r *http.Request) (any, error) {
		var val T
		if err := json.NewDecoder(r.Body).Decode(&val); err != nil {
			return nil, Malformed{Err: fmt.Errorf("请求内容无效 %w", err)}
		}
		return fn(r, val)
	}
}

// 模块停用时保留历史与配置读取。每次请求都读取当前开关，启停无需重建路由。
func (register Route) ForModule(check func() error) Route {
	return func(pattern string, status int, fn Endpoint) {
		if strings.HasPrefix(pattern, "GET ") {
			register(pattern, status, fn)
			return
		}
		register(pattern, status, func(r *http.Request) (any, error) {
			if err := check(); err != nil {
				return nil, err
			}
			return fn(r)
		})
	}
}
