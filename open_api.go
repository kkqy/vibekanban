package main

import (
	"database/sql"
	"encoding/json/v2"
	"errors"
	"io/fs"
	"net/http"
	"slices"
	"strings"

	"github.com/kkqy/vibekanban/internal/board"
)

func registerOperations(b *board.Board, route routeFunc) {
	route("GET /apps", 200, func(r *http.Request) (any, error) { return b.ExternalApps() })
	route("POST /apps", 201, body(func(r *http.Request, v board.ExternalApp) (any, error) {
		return b.SaveExternalApp("", v.Name, true, false)
	}))
	route("PUT /apps/{appId}", 200, body(func(r *http.Request, v board.ExternalApp) (any, error) {
		return b.SaveExternalApp(r.PathValue("appId"), v.Name, v.Enabled, false)
	}))
	route("POST /apps/{appId}/rotate", 200, func(r *http.Request) (any, error) {
		return b.SaveExternalApp(r.PathValue("appId"), "", false, true)
	})
	route("GET /operations/{operationId}/access", 200, func(r *http.Request) (any, error) {
		return b.OperationAccess(r.PathValue("operationId"))
	})
	route("PUT /operations/{operationId}/access", 200, body(func(r *http.Request, v board.AccessSettings) (any, error) {
		return b.SaveOperationAccess(r.PathValue("operationId"), v)
	}))
	route("POST /operations/{operationId}/test-call", 202, func(r *http.Request) (any, error) {
		return startOperation(b, r, nil, r.PathValue("operationId"))
	})
	route("GET /projects/{projectId}/calls", 200, func(r *http.Request) (any, error) {
		return b.ProjectCalls(r.PathValue("projectId"), r.URL.Query().Get("operationId"))
	})
	route("GET /calls/{callId}", 200, func(r *http.Request) (any, error) {
		return b.OperationCall(r.PathValue("callId"))
	})
}

func startOperation(b *board.Board, r *http.Request, app *board.ExternalApp, key string) (any, error) {
	var in board.CallInput
	if err := json.UnmarshalRead(r.Body, &in, json.RejectUnknownMembers(true)); err != nil || in.Args == nil {
		return nil, malformed{Err: errors.New("请提交包含 args 对象的 JSON 请求，可选填 externalId")}
	}
	return b.StartCall(app, key, r.Header.Get("Idempotency-Key"), in)
}

// 开放接口只报告调用方能处理的问题，执行诊断保留在管理端。
func openFailure(w http.ResponseWriter, err error) {
	status, code, msg := 500, "internal_error", "服务暂时无法处理请求"
	_, badRequest := errors.AsType[malformed](err)
	switch {
	case badRequest:
		status, code, msg = 400, "bad_request", err.Error()
	case errors.Is(err, sql.ErrNoRows), errors.Is(err, board.ErrMissing), errors.Is(err, fs.ErrNotExist):
		status, code, msg = 404, "not_found", "找不到指定的操作、调用或文件"
	case errors.Is(err, board.ErrIdempotencyConflict):
		status, code, msg = 409, "idempotency_conflict", err.Error()
	case errors.Is(err, board.ErrOperationUnavailable):
		status, code, msg = 409, "operation_unavailable", board.ErrOperationUnavailable.Error()
	case errors.Is(err, board.ErrCallInput):
		status, code, msg = 422, "invalid_input", err.Error()
	}
	writeJSON(w, status, map[string]string{"code": code, "error": msg})
}

// 独立的应用身份只在开放接口生效，不接受管理会话或本机免登录。
func openAPI(b *board.Board) http.Handler {
	mux := http.NewServeMux()
	route := func(pattern string, status int, fn func(http.ResponseWriter, *http.Request, board.ExternalApp) (any, error)) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
			if !strings.EqualFold(scheme, "Bearer") {
				token = ""
			}
			app, err := b.AuthenticateApp(token)
			if errors.Is(err, sql.ErrNoRows) {
				writeJSON(w, 401, map[string]string{"code": "invalid_token", "error": "请提供有效的应用密钥"})
				return
			}
			if err != nil {
				openFailure(w, err)
				return
			}
			result, err := fn(w, r, app)
			if err != nil {
				openFailure(w, err)
				return
			}
			if result != nil {
				writeJSON(w, status, result)
			}
		})
	}
	route("GET /api/open/v1/operations", 200, func(_ http.ResponseWriter, r *http.Request, app board.ExternalApp) (any, error) {
		return b.ExternalOperations(app.ID)
	})
	route("GET /api/open/v1/operations/{key}", 200, func(_ http.ResponseWriter, r *http.Request, app board.ExternalApp) (any, error) {
		return b.ExternalOperation(app.ID, r.PathValue("key"))
	})
	route("POST /api/open/v1/operations/{key}/calls", 202, func(_ http.ResponseWriter, r *http.Request, app board.ExternalApp) (any, error) {
		return startOperation(b, r, &app, r.PathValue("key"))
	})
	route("GET /api/open/v1/calls/{callId}", 200, func(_ http.ResponseWriter, r *http.Request, app board.ExternalApp) (any, error) {
		return b.AppCall(app.ID, r.PathValue("callId"))
	})
	route("GET /api/open/v1/calls/{callId}/files/{fileId}", 200, func(w http.ResponseWriter, r *http.Request, app board.ExternalApp) (any, error) {
		call, err := b.AppCall(app.ID, r.PathValue("callId"))
		if err != nil {
			return nil, err
		}
		id := r.PathValue("fileId")
		if !slices.ContainsFunc(call.Files, func(f board.CallFile) bool { return f.ID == id }) {
			return nil, board.ErrMissing
		}
		return nil, serveArtifact(w, r, b, id)
	})
	return mux
}
