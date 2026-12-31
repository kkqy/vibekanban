package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/board"
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/modules"
)

type endpoint = modhost.Endpoint
type routeFunc = modhost.Route

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

type malformed = modhost.Malformed

func body[T any](fn func(*http.Request, T) (any, error)) endpoint {
	return modhost.Body(fn)
}

func failure(err error) (int, bp.Values) {
	status, code, msg := 422, "invalid_input", err.Error()
	var syntax malformed
	var issues board.InvalidGraph
	var diag *bp.Diagnostic
	var details []bp.Diagnostic
	switch {
	case errors.As(err, &syntax):
		status, code = 400, "bad_request"
	case errors.Is(err, sql.ErrNoRows), errors.Is(err, board.ErrMissing):
		status, code, msg = 404, "not_found", board.ErrMissing.Error()
	case errors.Is(err, board.ErrModuleDisabled):
		status, code = 409, "module_disabled"
	case errors.Is(err, board.ErrOperationUnavailable), errors.Is(err, board.ErrBlueprintConflict), errors.Is(err, board.ErrConflict), errors.Is(err, board.ErrProjectConflict), errors.Is(err, board.ErrDocumentConflict):
		status, code = 409, "conflict"
	case errors.As(err, &issues):
		code, details = "invalid_graph", issues
	case errors.As(err, &diag):
		code, details = diag.Code, []bp.Diagnostic{*diag}
	}
	out := bp.Values{"code": code, "error": msg}
	if len(details) > 0 {
		out["diagnostics"] = details
	}
	return status, out
}

func registerAPI(mux *http.ServeMux, b *board.Board, previews *webPreviews, api func(string, endpoint)) {
	var route routeFunc = func(pattern string, status int, fn endpoint) {
		method, path, _ := strings.Cut(pattern, " ")
		mux.HandleFunc(method+" /api/v1"+path, func(w http.ResponseWriter, r *http.Request) {
			code := status
			result, err := fn(r)
			if err != nil {
				code, result = failure(err)
			}
			writeJSON(w, code, result)
		})
	}
	registerSettings(b, route)
	registerProjects(b, route)
	registerDocumentDownloads(mux, b)
	registerFiles(mux, b, route, previews)
	registerArtifacts(mux, b, route)
	registerBlueprints(b, route)
	registerOperations(b, route)
	registerHistory(b, route)
	registerWorkspaces(b, route)
	registerAgentCalls(b, route)
	legacy := modhost.Route(func(pattern string, _ int, fn endpoint) { api(pattern, fn) })
	b.RegisterModuleRoutes(route, legacy)
}

func registerWorkspaces(b *board.Board, route routeFunc) {
	route("GET /tasks/{taskId}/workspace", 200, func(r *http.Request) (any, error) {
		id, _ := strconv.ParseInt(r.PathValue("taskId"), 10, 64)
		return b.WorkspaceChanges(r.Context(), id, r.URL.Query().Get("previous") == "true")
	})
	route("DELETE /tasks/{taskId}/workspace", 200, func(r *http.Request) (any, error) {
		id, _ := strconv.ParseInt(r.PathValue("taskId"), 10, 64)
		return bp.Values{"removed": true}, b.RemoveWorkspace(r.Context(), id)
	})
}

// 已开始的调用即使在模块停用后仍要能处理，因此由宿主注册这些执行接口。
func registerAgentCalls(b *board.Board, route routeFunc) {
	callStep := func(r *http.Request) int64 {
		id, _ := strconv.ParseInt(r.PathValue("stepId"), 10, 64)
		return id
	}
	route("GET /agent-quotas", 200, func(r *http.Request) (any, error) { return b.Agents.Quotas() })
	route("GET /agent-calls", 200, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		task, _ := strconv.ParseInt(q.Get("taskId"), 10, 64)
		before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
		limit, _ := strconv.Atoi(q.Get("limit"))
		return b.AgentCalls(board.AgentFilter{
			Project: q.Get("projectId"), Provider: q.Get("provider"), Status: q.Get("status"),
			Session: q.Get("session"), Before: before, Task: task, Limit: limit,
		})
	})
	route("GET /agent-calls/{stepId}", 200, func(r *http.Request) (any, error) { return b.AgentCall(callStep(r)) })
	route("GET /agent-calls/{stepId}/events", 200, func(r *http.Request) (any, error) {
		after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		return b.Agents.Events(callStep(r), after, limit)
	})
	route("POST /agent-calls/{stepId}/input", 200, body(func(r *http.Request, v struct {
		Text      string
		Immediate bool
	}) (any, error) {
		return bp.Values{"accepted": true}, b.AgentInput(callStep(r), v.Text, v.Immediate)
	}))
	route("POST /agent-calls/{stepId}/end", 202, func(r *http.Request) (any, error) { return bp.Values{"accepted": true}, b.EndAgent(callStep(r)) })
}

func registerSettings(b *board.Board, route routeFunc) {
	route("GET /modules/pages", 200, func(r *http.Request) (any, error) { return b.ModulePages(), nil })
	route("GET /modules", 200, func(r *http.Request) (any, error) { return b.Modules() })
	type moduleUpdate struct {
		Enabled  bool              `json:"enabled"`
		Settings map[string]string `json:"settings"`
	}
	route("PUT /modules/{moduleId}", 200, body(func(r *http.Request, update moduleUpdate) (any, error) {
		return b.SaveModule(r.PathValue("moduleId"), update.Enabled, update.Settings)
	}))
	route("GET /settings", 200, func(r *http.Request) (any, error) { return b.Settings(), nil })
	route("GET /storage", 200, func(r *http.Request) (any, error) {
		days := b.Settings().RetentionDays
		if raw := r.URL.Query().Get("days"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil {
				return nil, malformed{Err: errors.New("保留天数应为整数")}
			}
			days = n
		}
		return b.Storage(days)
	})
	route("POST /storage/cleanup", 200, body(func(r *http.Request, input struct{ Days int }) (any, error) {
		return b.CleanHistory(input.Days)
	}))
	route("PUT /settings", 200, body(func(r *http.Request, s board.Settings) (any, error) { return b.SaveSettings(s) }))

}

func registerProjects(b *board.Board, route routeFunc) {
	route("GET /projects", 200, func(r *http.Request) (any, error) { return b.Projects() })
	route("GET /projects/{projectId}/backup", 200, func(r *http.Request) (any, error) {
		return b.ExportProject(r.PathValue("projectId"))
	})
	route("POST /projects/restore", 201, body(func(r *http.Request, input board.RestoreInput) (any, error) {
		return b.RestoreProject(r.Context(), input)
	}))
	route("GET /project-directories", 200, func(r *http.Request) (any, error) {
		return b.ProjectDirectories(r.URL.Query().Get("path"))
	})
	route("POST /projects/preview", 200, body(func(r *http.Request, v bp.Values) (any, error) {
		return b.PreviewProject(v)
	}))
	route("POST /projects", 201, body(func(r *http.Request, v bp.Values) (any, error) {
		return b.CreateProject(r.Context(), v)
	}))
	route("GET /projects/{projectId}", 200, func(r *http.Request) (any, error) { return b.Project(r.PathValue("projectId")) })
	route("PATCH /projects/{projectId}", 200, body(func(r *http.Request, v bp.Values) (any, error) { return b.SaveProject(r.PathValue("projectId"), v) }))
	route("GET /projects/{projectId}/board", 200, func(r *http.Request) (any, error) {
		return b.Board(r.PathValue("projectId"), r.URL.Query().Get("includeArchived") == "true")
	})
	route("POST /projects/{projectId}/tasks", 201, body(func(r *http.Request, v bp.Values) (any, error) {
		return b.ChangeTask(r.PathValue("projectId"), 0, v, false)
	}))
	route("GET /tasks/{id}", 200, func(r *http.Request) (any, error) {
		return b.TaskDetail(taskID(r), r.URL.Query().Get("summary") == "true")
	})
	route("PATCH /tasks/{id}", 200, body(func(r *http.Request, v bp.Values) (any, error) { return b.ChangeTask("", taskID(r), v, false) }))
	route("DELETE /tasks/{id}", 200, func(r *http.Request) (any, error) { return b.ChangeTask("", taskID(r), nil, true) })
}

func registerBlueprints(b *board.Board, route routeFunc) {
	route("GET /projects/{projectId}/catalog", 200, func(r *http.Request) (any, error) { return b.Catalog(r.PathValue("projectId")) })
	route("GET /types", 200, func(r *http.Request) (any, error) {
		// 历史版本仍可解释旧代理值，供用户新选的类型只列出外部客户端。
		type builtin struct {
			bp.TypeDef
			ModuleID   string `json:"moduleId,omitempty"`
			ModuleName string `json:"moduleName,omitempty"`
		}
		owners := map[string]builtin{}
		for _, m := range modules.All() {
			for _, t := range m.Types {
				owners[t.ID] = builtin{ModuleID: m.ID, ModuleName: m.Name}
			}
		}
		types := make([]builtin, 0, len(bp.Builtins()))
		for _, d := range bp.Builtins() {
			t := owners[d.ID]
			t.TypeDef = d.Visible()
			types = append(types, t)
		}
		return types, nil
	})
	route("POST /projects/{projectId}/types", 201, body(func(r *http.Request, t bp.TypeDef) (any, error) { return b.SaveType(r.PathValue("projectId"), "", t) }))
	route("PUT /types/{typeId}", 200, body(func(r *http.Request, t bp.TypeDef) (any, error) { return b.SaveType("", r.PathValue("typeId"), t) }))
	route("POST /projects/{projectId}/operations", 201, body(func(r *http.Request, o bp.Operation) (any, error) {
		return b.SaveOperation(r.PathValue("projectId"), "", o, false)
	}))
	route("PUT /operations/{operationId}", 200, body(func(r *http.Request, o bp.Operation) (any, error) {
		return b.SaveOperation("", r.PathValue("operationId"), o, false)
	}))
	type copyParams struct {
		ProjectID        string
		TaskDefaults     map[string]int64
		DocumentDefaults map[string]string
	}
	route("POST /operations/{operationId}/copy", 201, body(func(r *http.Request, v copyParams) (any, error) {
		return b.CopyOperation(r.PathValue("operationId"), v.ProjectID, v.TaskDefaults, v.DocumentDefaults)
	}))
	route("POST /operations/{operationId}/reset", 200, func(r *http.Request) (any, error) {
		return b.SaveOperation("", r.PathValue("operationId"), bp.Operation{}, true)
	})
	route("POST /operations/{operationId}/trigger", 202, body(func(r *http.Request, v board.TriggerInput) (any, error) {
		return b.Trigger(r.PathValue("operationId"), v)
	}))
	route("GET /nodes", 200, func(r *http.Request) (any, error) {
		catalog, err := nodeCatalog()
		nodes := slices.Clone(catalog.nodes)
		problems := b.ModuleProblems()
		for i, n := range nodes {
			nodes[i].Problem = problems[n.ModuleID]
		}
		return nodes, err
	})
	route("GET /nodes/help", 200, func(r *http.Request) (any, error) {
		catalog, err := nodeCatalog()
		return catalog.help, err
	})
	route("POST /projects/{projectId}/verification-blueprint", 201, body(func(r *http.Request, v board.VerificationTemplate) (any, error) {
		return b.CreateVerification(r.PathValue("projectId"), v)
	}))
	route("GET /projects/{projectId}/blueprints", 200, func(r *http.Request) (any, error) { return b.Blueprints(r.PathValue("projectId")) })
	type create struct {
		Name    string
		Enabled bool
		Graph   bp.Graph
	}
	route("POST /projects/{projectId}/blueprints", 201, body(func(r *http.Request, v create) (any, error) {
		return b.CreateBlueprint(r.PathValue("projectId"), v.Name, v.Enabled, v.Graph)
	}))
	type save struct {
		Graph       bp.Graph
		BaseVersion int
	}
	route("POST /projects/{projectId}/validate", 200, body(func(r *http.Request, v save) (any, error) {
		issues, err := b.Validate(r.PathValue("projectId"), v.Graph)
		return bp.Values{"valid": len(issues) == 0, "diagnostics": issues}, err
	}))
	type inspect struct {
		Graph   bp.Graph
		Catalog *bp.Catalog
	}
	route("POST /projects/{projectId}/ports", 200, body(func(r *http.Request, v inspect) (any, error) {
		return b.Ports(r.PathValue("projectId"), v.Graph, v.Catalog)
	}))
	route("GET /blueprints/{blueprintId}", 200, func(r *http.Request) (any, error) {
		v, _ := strconv.Atoi(r.URL.Query().Get("version"))
		return b.Revision(r.PathValue("blueprintId"), v)
	})
	type patch struct {
		Name    *string
		Enabled *bool
	}
	route("PATCH /blueprints/{blueprintId}", 200, body(func(r *http.Request, v patch) (any, error) {
		return b.UpdateBlueprint(r.PathValue("blueprintId"), v.Name, v.Enabled)
	}))
	route("GET /blueprints/{blueprintId}/versions", 200, func(r *http.Request) (any, error) { return b.Versions(r.PathValue("blueprintId")) })
	route("POST /blueprints/{blueprintId}/versions", 201, body(func(r *http.Request, v save) (any, error) {
		if v.BaseVersion <= 0 {
			return nil, malformed{Err: errors.New("请提供编辑时的蓝图版本")}
		}
		return b.SaveBlueprint(r.PathValue("blueprintId"), v.BaseVersion, v.Graph)
	}))
	route("GET /blueprints/{blueprintId}/active-steps", 200, func(r *http.Request) (any, error) {
		version, err := strconv.Atoi(r.URL.Query().Get("version"))
		if err != nil || version <= 0 {
			return nil, malformed{Err: errors.New("请提供有效的蓝图版本")}
		}
		return b.ActiveSteps(r.PathValue("blueprintId"), version)
	})
	route("GET /blueprints/{blueprintId}/variables", 200, func(r *http.Request) (any, error) { return b.Variables(r.PathValue("blueprintId")) })
	type write struct {
		Path  []string
		Value any
	}
	route("PATCH /blueprints/{blueprintId}/variables/{variableId}", 200, body(func(r *http.Request, v write) (any, error) {
		return b.SetVariable(r.PathValue("blueprintId"), r.PathValue("variableId"), v.Path, v.Value, false)
	}))
	route("POST /blueprints/{blueprintId}/variables/{variableId}/reset", 200, func(r *http.Request) (any, error) {
		return b.SetVariable(r.PathValue("blueprintId"), r.PathValue("variableId"), nil, nil, true)
	})
}

func registerHistory(b *board.Board, route routeFunc) {
	route("GET /monitor", 200, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		return b.Monitor(q.Get("projectId"), q.Get("state"), offset)
	})
	history := func(events bool) endpoint {
		return func(r *http.Request) (any, error) {
			q := r.URL.Query()
			f := board.Filter{Project: q.Get("projectId"), Blueprint: q.Get("blueprintId"), Status: q.Get("status"), Cursor: q.Get("cursor"), Event: q.Get("eventId"), Operation: q.Get("operationId")}
			f.Task, _ = strconv.ParseInt(q.Get("taskId"), 10, 64)
			f.Limit, _ = strconv.Atoi(q.Get("limit"))
			for key, dest := range map[string]*time.Time{"from": &f.From, "to": &f.To} {
				if val := q.Get(key); val != "" {
					t, err := time.Parse(time.RFC3339Nano, val)
					if err != nil {
						return nil, malformed{Err: errors.New("时间格式应为 RFC 3339")}
					}
					*dest = t
				}
			}
			return b.History(f, events)
		}
	}
	route("GET /events", 200, history(true))
	route("GET /events/{eventId}", 200, func(r *http.Request) (any, error) { return b.Event(r.PathValue("eventId")) })
	route("POST /events/{eventId}/stop", 200, func(r *http.Request) (any, error) { return b.StopChain(r.PathValue("eventId")) })
	route("GET /runs", 200, history(false))
	route("GET /runs/{runId}", 200, func(r *http.Request) (any, error) {
		if r.URL.Query().Get("summary") == "true" {
			return b.RunSummary(r.PathValue("runId"))
		}
		return b.RunDetail(r.PathValue("runId"))
	})
	route("GET /runs/{runId}/steps", 200, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		f := board.StepFilter{NodeID: q.Get("nodeId"), Errors: q.Get("errors") == "true"}
		if q.Has("limit") {
			limit, err := strconv.Atoi(q.Get("limit"))
			if err != nil || limit < 1 || limit > 100 {
				return nil, malformed{Err: errors.New("每页应为 1 到 100 个步骤")}
			}
			f.Limit = limit
		}
		for _, key := range []string{"before", "after", "around"} {
			if !q.Has(key) {
				continue
			}
			if f.Cursor != "" {
				return nil, malformed{Err: errors.New("只能指定一个分页位置")}
			}
			id, err := strconv.ParseInt(q.Get(key), 10, 64)
			if err != nil || id < 0 || id == 0 && key != "after" {
				return nil, malformed{Err: errors.New("步骤编号无效")}
			}
			f.Cursor, f.StepID = key, id
		}
		return b.RunSteps(r.PathValue("runId"), f)
	})
	route("GET /runs/{runId}/steps/{stepId}", 200, func(r *http.Request) (any, error) {
		id, _ := strconv.ParseInt(r.PathValue("stepId"), 10, 64)
		return b.StepDetail(r.PathValue("runId"), id)
	})
	route("POST /runs/{runId}/stop", 200, func(r *http.Request) (any, error) { return b.Stop(r.PathValue("runId")) })
	route("POST /runs/{runId}/retry", 202, body(func(r *http.Request, v struct{ Mode string }) (any, error) {
		return b.Retry(r.PathValue("runId"), v.Mode)
	}))
	route("GET /requests", 200, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		id, _ := strconv.ParseInt(q.Get("taskId"), 10, 64)
		return b.Requests(q.Get("projectId"), id, q.Get("runId"), q.Get("summary") == "true")
	})
	route("GET /requests/{requestId}", 200, func(r *http.Request) (any, error) { return b.Request(r.PathValue("requestId")) })
	route("POST /requests/{requestId}/answer", 200, body(func(r *http.Request, v board.Answer) (any, error) { return b.Answer(r.PathValue("requestId"), v) }))
}
