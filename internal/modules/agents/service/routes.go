package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/modhost"
)

func (b *Agents) ProviderViews() ([]object, error) {
	providers, err := b.Providers()
	if err != nil {
		return nil, err
	}
	items := make([]object, 0, len(providers))
	for _, p := range providers {
		models := []string{}
		if model := p.Launches.Current().Model; model != "" {
			models = append(models, model)
		}
		items = append(items, object{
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

func (b *Agents) Register(route, legacy modhost.Route) {
	route("GET /profiles", 200, func(r *http.Request) (any, error) { return b.Profiles() })
	route("POST /profiles", 201, modhost.Body(func(r *http.Request, v Profile) (any, error) { return b.SaveProfile("", v) }))
	route("PUT /profiles/{profileId}", 200, modhost.Body(func(r *http.Request, v Profile) (any, error) { return b.SaveProfile(r.PathValue("profileId"), v) }))
	route("GET /suppliers", 200, func(r *http.Request) (any, error) {
		if r.URL.Query().Get("summary") == "true" {
			return b.SupplierSummaries()
		}
		return b.Suppliers()
	})
	route("GET /suppliers/{supplierId}", 200, func(r *http.Request) (any, error) {
		return b.Supplier(r.PathValue("supplierId"))
	})
	route("POST /suppliers", 201, modhost.Body(func(r *http.Request, s SupplierConfig) (any, error) {
		return b.ConfigureSupplier(r.Context(), "", s)
	}))
	route("PUT /suppliers/{supplierId}", 200, modhost.Body(func(r *http.Request, s SupplierConfig) (any, error) {
		return b.ConfigureSupplier(r.Context(), r.PathValue("supplierId"), s)
	}))
	route("POST /suppliers/{supplierId}/models/refresh", 200, func(r *http.Request) (any, error) {
		return b.RefreshSupplierModels(r.Context(), r.PathValue("supplierId"))
	})
	route("PUT /suppliers/{supplierId}/models", 200, modhost.Body(func(r *http.Request, in struct {
		DefaultModel string
		Models       []agent.Model
	}) (any, error) {
		return b.SaveSupplierModels(r.PathValue("supplierId"), in.DefaultModel, in.Models)
	}))
	route("POST /suppliers/{supplierId}/apply", 200, modhost.Body(func(r *http.Request, targets SupplierTargets) (any, error) {
		return targets, b.ApplySupplier(r.PathValue("supplierId"), targets)
	}))
	route("DELETE /suppliers/{supplierId}", 200, func(r *http.Request) (any, error) {
		id := r.PathValue("supplierId")
		return object{"id": id}, b.RemoveSupplier(id)
	})
	route("PUT /providers/{providerId}/supplier", 200, modhost.Body(func(r *http.Request, v struct {
		SupplierID string `json:"supplierId"`
	}) (any, error) {
		return v, b.SetDefaultSupplier(r.PathValue("providerId"), v.SupplierID)
	}))
	route("GET /providers", 200, func(r *http.Request) (any, error) { return b.ProviderViews() })
	route("PUT /providers/{providerId}/launches", 200, modhost.Body(func(r *http.Request, set agent.LaunchSet) (any, error) {
		return b.SaveLaunches(r.PathValue("providerId"), set)
	}))
	route("POST /providers/{providerId}/versions", 200, func(r *http.Request) (any, error) {
		return b.ClientVersions(r.Context(), r.PathValue("providerId"))
	})
	route("POST /providers/{providerId}/install", 202, modhost.Body(func(r *http.Request, v struct{ Action, Version string }) (any, error) {
		return b.StartInstallation(r.PathValue("providerId"), v.Action, v.Version)
	}))
	route("POST /providers/{providerId}/install/cancel", 202, func(r *http.Request) (any, error) {
		id := r.PathValue("providerId")
		return object{"id": id}, b.CancelInstallation(id)
	})
	route("GET /extensions", 200, func(r *http.Request) (any, error) { return b.Extensions() })
	route("POST /extensions", 201, modhost.Body(func(r *http.Request, v agent.Extension) (any, error) { return b.SaveExtension("", v) }))
	route("GET /extensions/{extensionId}", 200, func(r *http.Request) (any, error) { return b.Extension(r.PathValue("extensionId")) })
	route("PUT /extensions/{extensionId}", 200, modhost.Body(func(r *http.Request, v agent.Extension) (any, error) {
		return b.SaveExtension(r.PathValue("extensionId"), v)
	}))
	route("DELETE /extensions/{extensionId}", 200, func(r *http.Request) (any, error) {
		id := r.PathValue("extensionId")
		return object{"id": id}, b.RemoveExtension(id)
	})
	route("PUT /extensions/activation", 200, modhost.Body(func(r *http.Request, v ExtensionSelection) (any, error) {
		return v, b.SetExtensions(v)
	}))
	route("POST /extensions/{extensionId}/tools", 200, modhost.Body(func(r *http.Request, v struct{ ProjectID string }) (any, error) {
		return b.Tools(r.Context(), v.ProjectID, r.PathValue("extensionId"))
	}))
	route("GET /settings/keys", 200, func(r *http.Request) (any, error) { return b.Keys() })
	route("PUT /settings/keys/{name}", 200, modhost.Body(func(r *http.Request, in struct{ Value string }) (any, error) {
		return b.SetKey(r.PathValue("name"), in.Value, false)
	}))
	route("DELETE /settings/keys/{name}", 200, func(r *http.Request) (any, error) {
		return b.SetKey(r.PathValue("name"), "", true)
	})
	legacy("POST /api/import", 200, func(r *http.Request) (any, error) {
		var in struct {
			Scan     bool
			Files    []agent.ImportFile
			Selected []string
		}
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			return nil, err
		}
		var items []agent.Extension
		var problems []string
		if in.Scan {
			items, problems = agent.Discover(b.ImportDir())
		}
		for _, f := range in.Files {
			parsed, err := agent.ParseFile(f)
			if err != nil {
				problems = append(problems, f.Name+"："+err.Error())
				continue
			}
			items = append(items, parsed...)
		}
		var summaries []agent.Summary
		var selected []agent.Extension
		for _, item := range items {
			summaries = append(summaries, item.Summary)
			if slices.Contains(in.Selected, item.Source+"\n"+item.ID) {
				selected = append(selected, item)
			}
		}
		if len(in.Selected) > 0 {
			if len(selected) == 0 {
				return nil, errors.New("未找到选中的配置，请重新预览")
			}
			if err := b.Import(selected); err != nil {
				return nil, err
			}
		}
		return map[string]any{"items": summaries, "problems": problems, "imported": len(selected)}, nil
	})
	legacy("POST /api/mcp/test", 200, func(r *http.Request) (any, error) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		return b.TestMCP(ctx, r.URL.Query().Get("id"))
	})
	legacy("DELETE /api/extensions", 200, func(r *http.Request) (any, error) {
		return nil, b.RemoveExtension(r.URL.Query().Get("id"))
	})
}
