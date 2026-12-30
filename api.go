package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/board"
	"github.com/kkqy/vibekanban/internal/modules"
)

type endpoint func(*http.Request) (any, error)
type routeFunc func(pattern string, status int, fn endpoint)

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

type malformed struct{ error }

func body[T any](fn func(*http.Request, T) (any, error)) endpoint {
	return func(r *http.Request) (any, error) {
		var val T
		if err := json.NewDecoder(r.Body).Decode(&val); err != nil {
			return nil, malformed{fmt.Errorf("请求内容无效 %w", err)}
		}
		return fn(r, val)
	}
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

func providerViews(b *board.Board) ([]bp.Values, error) {
	providers, err := b.Providers()
	if err != nil {
		return nil, err
	}
	items := make([]bp.Values, 0, len(providers))
	for _, p := range providers {
		models := []string{}
		if model := p.Launches.Current().Model; model != "" {
			models = append(models, model)
		}
		items = append(items, bp.Values{
			"id": p.ID, "name": p.Name, "available": p.Available, "models": models,
			"executable": p.Executable, "problem": p.Problem, "launches": p.Launches,
			"managed": p.Managed, "installation": b.Installation(p.ID), "keyName": agent.ClientKey(p.ID),
			"package":   agent.ClientPackage(p.ID),
			"protocols": agent.Protocols(p.ID), "defaultSupplierId": p.DefaultSupplierID,
			"customModel": true, "sessions": true, "tools": true, "skills": true,
			"structured": "validated", "progress": true, "usage": true,
		})
	}
	return items, nil
}

func registerAPI(mux *http.ServeMux, b *board.Board, previews *webPreviews) {
	route := func(pattern string, status int, fn endpoint) {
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
	registerDocuments(mux, b, route)
	registerFiles(mux, b, route, previews)
	registerArtifacts(mux, b, route)
	registerBlueprints(b, route)
	registerOperations(b, route)
	registerHistory(b, route)
	registerAgents(b, route)
}

func registerSettings(b *board.Board, route routeFunc) {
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
				return nil, malformed{errors.New("保留天数应为整数")}
			}
			days = n
		}
		return b.Storage(days)
	})
	route("POST /storage/cleanup", 200, body(func(r *http.Request, input struct{ Days int }) (any, error) {
		return b.CleanHistory(input.Days)
	}))
	route("PUT /settings", 200, body(func(r *http.Request, s board.Settings) (any, error) { return b.SaveSettings(s) }))
	route("GET /settings/keys", 200, func(r *http.Request) (any, error) { return b.Keys() })
	route("PUT /settings/keys/{name}", 200, body(func(r *http.Request, in struct{ Value string }) (any, error) {
		return b.SetKey(r.PathValue("name"), in.Value, false)
	}))
	route("DELETE /settings/keys/{name}", 200, func(r *http.Request) (any, error) {
		return b.SetKey(r.PathValue("name"), "", true)
	})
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
			if d.ID == "provider" {
				d.Members = slices.DeleteFunc(slices.Clone(d.Members), func(m bp.Member) bool { return m.ID == "api" })
			}
			t := owners[d.ID]
			t.TypeDef = d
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
			return nil, malformed{errors.New("请提供编辑时的蓝图版本")}
		}
		return b.SaveBlueprint(r.PathValue("blueprintId"), v.BaseVersion, v.Graph)
	}))
	route("GET /blueprints/{blueprintId}/active-steps", 200, func(r *http.Request) (any, error) {
		version, err := strconv.Atoi(r.URL.Query().Get("version"))
		if err != nil || version <= 0 {
			return nil, malformed{errors.New("请提供有效的蓝图版本")}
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
						return nil, malformed{errors.New("时间格式应为 RFC 3339")}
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
				return nil, malformed{errors.New("每页应为 1 到 100 个步骤")}
			}
			f.Limit = limit
		}
		for _, key := range []string{"before", "after", "around"} {
			if !q.Has(key) {
				continue
			}
			if f.Cursor != "" {
				return nil, malformed{errors.New("只能指定一个分页位置")}
			}
			id, err := strconv.ParseInt(q.Get(key), 10, 64)
			if err != nil || id < 0 || id == 0 && key != "after" {
				return nil, malformed{errors.New("步骤编号无效")}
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

func registerAgents(b *board.Board, route routeFunc) {
	route("GET /profiles", 200, func(r *http.Request) (any, error) { return b.Profiles() })
	route("POST /profiles", 201, body(func(r *http.Request, v board.Profile) (any, error) { return b.SaveProfile("", v) }))
	route("PUT /profiles/{profileId}", 200, body(func(r *http.Request, v board.Profile) (any, error) { return b.SaveProfile(r.PathValue("profileId"), v) }))
	route("GET /suppliers", 200, func(r *http.Request) (any, error) {
		if r.URL.Query().Get("summary") == "true" {
			return b.SupplierSummaries()
		}
		return b.Suppliers()
	})
	route("GET /suppliers/{supplierId}", 200, func(r *http.Request) (any, error) {
		return b.Supplier(r.PathValue("supplierId"))
	})
	route("POST /suppliers", 201, body(func(r *http.Request, s board.SupplierConfig) (any, error) {
		return b.ConfigureSupplier(r.Context(), "", s)
	}))
	route("PUT /suppliers/{supplierId}", 200, body(func(r *http.Request, s board.SupplierConfig) (any, error) {
		return b.ConfigureSupplier(r.Context(), r.PathValue("supplierId"), s)
	}))
	route("POST /suppliers/{supplierId}/models/refresh", 200, func(r *http.Request) (any, error) {
		return b.RefreshSupplierModels(r.Context(), r.PathValue("supplierId"))
	})
	route("PUT /suppliers/{supplierId}/models", 200, body(func(r *http.Request, in struct {
		DefaultModel string
		Models       []agent.Model
	}) (any, error) {
		return b.SaveSupplierModels(r.PathValue("supplierId"), in.DefaultModel, in.Models)
	}))
	route("POST /suppliers/{supplierId}/apply", 200, body(func(r *http.Request, targets board.SupplierTargets) (any, error) {
		return targets, b.ApplySupplier(r.PathValue("supplierId"), targets)
	}))
	route("DELETE /suppliers/{supplierId}", 200, func(r *http.Request) (any, error) {
		id := r.PathValue("supplierId")
		return bp.Values{"id": id}, b.RemoveSupplier(id)
	})
	route("PUT /providers/{providerId}/supplier", 200, body(func(r *http.Request, v struct {
		SupplierID string `json:"supplierId"`
	}) (any, error) {
		return v, b.SetDefaultSupplier(r.PathValue("providerId"), v.SupplierID)
	}))
	route("GET /providers", 200, func(r *http.Request) (any, error) { return providerViews(b) })
	route("PUT /providers/{providerId}/launches", 200, body(func(r *http.Request, set agent.LaunchSet) (any, error) {
		return b.SaveLaunches(r.PathValue("providerId"), set)
	}))
	route("POST /providers/{providerId}/versions", 200, func(r *http.Request) (any, error) {
		return b.ClientVersions(r.Context(), r.PathValue("providerId"))
	})
	route("POST /providers/{providerId}/install", 202, body(func(r *http.Request, v struct{ Action, Version string }) (any, error) {
		return b.StartInstallation(r.PathValue("providerId"), v.Action, v.Version)
	}))
	route("POST /providers/{providerId}/install/cancel", 202, func(r *http.Request) (any, error) {
		id := r.PathValue("providerId")
		return bp.Values{"id": id}, b.CancelInstallation(id)
	})
	route("GET /extensions", 200, func(r *http.Request) (any, error) { return b.Extensions() })
	route("POST /extensions", 201, body(func(r *http.Request, v agent.Extension) (any, error) { return b.SaveExtension("", v) }))
	route("GET /extensions/{extensionId}", 200, func(r *http.Request) (any, error) { return b.Extension(r.PathValue("extensionId")) })
	route("PUT /extensions/{extensionId}", 200, body(func(r *http.Request, v agent.Extension) (any, error) {
		return b.SaveExtension(r.PathValue("extensionId"), v)
	}))
	route("DELETE /extensions/{extensionId}", 200, func(r *http.Request) (any, error) {
		id := r.PathValue("extensionId")
		return bp.Values{"id": id}, b.RemoveExtension(id)
	})
	route("PUT /extensions/activation", 200, body(func(r *http.Request, v board.ExtensionSelection) (any, error) {
		return v, b.SetExtensions(v)
	}))
	route("POST /extensions/{extensionId}/tools", 200, body(func(r *http.Request, v struct{ ProjectID string }) (any, error) {
		return b.Tools(r.Context(), v.ProjectID, r.PathValue("extensionId"))
	}))
}
