package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/board"
)

type endpoint func(*http.Request) (any, error)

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
	case errors.Is(err, board.ErrBlueprintConflict), errors.Is(err, board.ErrConflict), errors.Is(err, board.ErrProjectConflict), errors.Is(err, board.ErrDocumentConflict):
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
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			code := status
			result, err := fn(r)
			if err != nil {
				code, result = failure(err)
			}
			w.WriteHeader(code)
			json.NewEncoder(w).Encode(result)
		})
	}
	route("GET /settings", 200, func(r *http.Request) (any, error) { return b.Settings(), nil })
	route("GET /monitor", 200, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		offset, _ := strconv.Atoi(q.Get("offset"))
		return b.Monitor(q.Get("projectId"), q.Get("state"), offset)
	})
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
	registerDocuments(mux, b, route)
	route("GET /projects/{projectId}/files", 200, func(r *http.Request) (any, error) { return projectDirectory(b, r) })
	route("GET /projects/{projectId}/file", 200, func(r *http.Request) (any, error) {
		f, err := openProjectFile(b, r, os.O_RDONLY)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return readProjectContent(f)
	})
	route("PUT /projects/{projectId}/file", 200, body(func(r *http.Request, input struct{ Text *string }) (any, error) { return saveProjectText(b, r, input) }))
	// 只整理传入的 Go 源码或选中的语句，写回文件仍由用户的保存操作完成。
	route("POST /format/go", 200, body(func(_ *http.Request, input struct{ Text *string }) (any, error) {
		if input.Text == nil {
			return nil, errors.New("请提供 Go 源码")
		}
		source, err := format.Source([]byte(*input.Text))
		if err != nil {
			return nil, fmt.Errorf("请检查 Go 语法，%w", err)
		}
		return bp.Values{"text": string(source)}, nil
	}))
	mux.HandleFunc("GET /api/v1/projects/{projectId}/media", func(w http.ResponseWriter, r *http.Request) { serveProjectMedia(b, w, r) })
	route("POST /projects/{projectId}/web-preview", 200, body(func(r *http.Request, input webPreviewInput) (any, error) {
		return previews.publish(b, r, input)
	}))
	route("GET /projects/{projectId}/board", 200, func(r *http.Request) (any, error) {
		return b.Board(r.PathValue("projectId"), r.URL.Query().Get("includeArchived") == "true")
	})
	route("POST /projects/{projectId}/tasks", 201, body(func(r *http.Request, v bp.Values) (any, error) {
		return b.ChangeTask(r.PathValue("projectId"), 0, v, false)
	}))
	route("GET /tasks/{id}", 200, func(r *http.Request) (any, error) { return b.TaskDetail(taskID(r)) })
	route("PATCH /tasks/{id}", 200, body(func(r *http.Request, v bp.Values) (any, error) { return b.ChangeTask("", taskID(r), v, false) }))
	route("DELETE /tasks/{id}", 200, func(r *http.Request) (any, error) { return b.ChangeTask("", taskID(r), nil, true) })
	route("GET /projects/{projectId}/catalog", 200, func(r *http.Request) (any, error) { return b.Catalog(r.PathValue("projectId")) })
	route("GET /types", 200, func(r *http.Request) (any, error) {
		// 历史版本仍可解释旧代理值，供用户新选的类型只列出外部客户端。
		types := slices.Clone(bp.Builtins())
		for i, d := range types {
			if d.ID == "provider" {
				types[i].Members = slices.DeleteFunc(slices.Clone(d.Members), func(m bp.Member) bool { return m.ID == "api" })
			}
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
		return b.CopyOperationWithDocuments(r.PathValue("operationId"), v.ProjectID, v.TaskDefaults, v.DocumentDefaults)
	}))
	route("POST /operations/{operationId}/reset", 200, func(r *http.Request) (any, error) {
		return b.SaveOperation("", r.PathValue("operationId"), bp.Operation{}, true)
	})
	type trigger struct {
		TaskID     int64
		DocumentID string
		Args       bp.Values
	}
	route("POST /operations/{operationId}/trigger", 202, body(func(r *http.Request, v trigger) (any, error) {
		return b.TriggerWithDocument(r.PathValue("operationId"), v.TaskID, v.DocumentID, v.Args)
	}))
	route("GET /nodes", 200, func(r *http.Request) (any, error) { return bp.Library(), nil })
	route("GET /nodes/help", 200, func(r *http.Request) (any, error) { return nodeHelp() })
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
		_, issues, err := b.Validate(r.PathValue("projectId"), v.Graph)
		return bp.Values{"valid": len(issues) == 0, "diagnostics": issues}, err
	}))
	type inspect struct {
		Graph   bp.Graph
		Catalog *bp.Catalog
	}
	route("POST /projects/{projectId}/ports", 200, body(func(r *http.Request, v inspect) (any, error) {
		if v.Catalog != nil {
			p, _ := bp.Compile(v.Graph, *v.Catalog)
			return p.Layout, nil
		}
		p, _, err := b.Validate(r.PathValue("projectId"), v.Graph)
		if err != nil {
			return nil, err
		}
		return p.Layout, nil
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
		return b.UpdateBlueprint(r.PathValue("blueprintId"), v.Name, v.Enabled, nil)
	}))
	route("GET /blueprints/{blueprintId}/versions", 200, func(r *http.Request) (any, error) { return b.Versions(r.PathValue("blueprintId")) })
	route("POST /blueprints/{blueprintId}/versions", 201, body(func(r *http.Request, v save) (any, error) {
		if v.BaseVersion <= 0 {
			return nil, malformed{errors.New("请提供编辑时的蓝图版本")}
		}
		return b.SaveBlueprint(r.PathValue("blueprintId"), v.BaseVersion, v.Graph)
	}))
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
	route("GET /runs/{runId}", 200, func(r *http.Request) (any, error) { return b.RunDetail(r.PathValue("runId")) })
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
