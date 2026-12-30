package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/tidwall/gjson"
)

type SupplierInfo struct {
	agent.Supplier
	MissingKey   bool   `json:"missingKey"`
	RefreshError string `json:"refreshError,omitempty"`
}

func (b *Agents) supplierInfo(s agent.Supplier) SupplierInfo {
	s.Clients = s.Endpoints()
	s.Catalog = s.AvailableModels()
	return SupplierInfo{Supplier: s, MissingKey: s.MissingKey(*b.Credentials.Load())}
}

func scanSupplier(row modhost.Scanner) (agent.Supplier, error) {
	var raw []byte
	var s agent.Supplier
	if err := row.Scan(&raw); err != nil {
		return s, err
	}
	err := json.Unmarshal(raw, &s)
	return s, err
}

func (b *Agents) Suppliers() ([]SupplierInfo, error) {
	return modhost.Collect(b.DB, `SELECT body FROM suppliers ORDER BY json_extract(body,'$.name'),id`, func(row modhost.Scanner) (SupplierInfo, error) {
		s, err := scanSupplier(row)
		return b.supplierInfo(s), err
	})
}

func (b *Agents) Supplier(id string) (SupplierInfo, error) {
	s, err := scanSupplier(b.DB.QueryRow("SELECT body FROM suppliers WHERE id=?", id))
	return b.supplierInfo(s), err
}

const supplierWithoutModels = `json_remove(body,'$.catalog','$.models')`

// 只有按协议自动选模型时才需要目录中的标识，顺序与 preferredModel 一致。
func (b *Agents) SupplierSummaries() ([]SupplierInfo, error) {
	return modhost.Collect(b.DB, `SELECT `+supplierWithoutModels+`,
		CASE WHEN json_extract(body,'$.baseUrl') IS NOT NULL AND coalesce(json_extract(body,'$.defaultModel'),'')=''
			THEN body ELSE '' END
		FROM suppliers ORDER BY json_extract(body,'$.name'),id`, func(row modhost.Scanner) (SupplierInfo, error) {
		var raw []byte
		var source string
		if err := row.Scan(&raw, &source); err != nil {
			return SupplierInfo{}, err
		}
		var s agent.Supplier
		if err := json.Unmarshal(raw, &s); err != nil {
			return SupplierInfo{}, err
		}
		if source != "" {
			catalog, manual := gjson.Get(source, "catalog"), gjson.Get(source, "models")
			s.Catalog = make([]agent.Model, 0, catalog.Get("#").Int()+manual.Get("#").Int())
			for _, models := range []gjson.Result{catalog, manual} {
				models.ForEach(func(_, model gjson.Result) bool {
					s.Catalog = append(s.Catalog, agent.Model{ID: model.Get("id").String()})
					return true
				})
			}
		}
		s.Clients = s.Endpoints()
		s.Catalog = nil
		return SupplierInfo{Supplier: s, MissingKey: s.MissingKey(*b.Credentials.Load())}, nil
	})
}

// 绑定只校验客户端兼容性，模型参数留到实际调用时选取。
const supplierBindingSQL = "SELECT " + supplierWithoutModels + " FROM suppliers WHERE id=?"

func Connection(q modhost.Queryer, client, id, model string, options agent.ModelOptions) (agent.Connection, error) {
	if id == "" || id == "native" {
		// Gemini 原生配置保留登录和会话目录，不覆盖调查代理的模型。
		options.InvestigatorModel = ""
		return agent.Connection{ModelOptions: options}, nil
	}
	return scanConnection(q.QueryRow("SELECT body FROM suppliers WHERE id=?", id), client, model, options)
}

func scanConnection(row modhost.Scanner, client, model string, options agent.ModelOptions) (agent.Connection, error) {
	s, err := scanSupplier(row)
	if errors.Is(err, sql.ErrNoRows) {
		return agent.Connection{}, errors.New("原供应商已移除，请重新选择供应商")
	}
	if err != nil {
		return agent.Connection{}, err
	}
	return s.ForClient(client, model, options)
}

// 更改客户端范围前指出仍在使用该接入的配置。历史快照不依赖当前供应商表。
func supplierUsage(tx *sql.Tx, id string, keep map[string]agent.Endpoint) error {
	rows, err := tx.Query(`SELECT provider, '客户端默认供应商' FROM agent_defaults WHERE supplier_id=?
		UNION ALL SELECT json_extract(value_json,'$.provider'), '代理配置「'||name||'」'
		FROM agent_profiles WHERE json_extract(value_json,'$.supplierId')=?`, id, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var client, source string
		if err := rows.Scan(&client, &source); err != nil {
			return err
		}
		if _, ok := keep[client]; !ok {
			return fmt.Errorf("%s 的%s仍在使用此供应商，请先更换", client, source)
		}
	}
	return rows.Err()
}

func (b *Agents) SaveSupplier(id string, s agent.Supplier) (SupplierInfo, error) {
	if err := s.Validate(); err != nil {
		return SupplierInfo{}, err
	}
	s.ID = id
	// 自动发现的目录和版本路径只由服务器更新，修改默认值和手工参数时保留。
	s.Catalog, s.OpenAIFallback = nil, false
	err := b.Update(func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM suppliers WHERE json_extract(body,'$.name')=? AND id!=?)`, s.Name, id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return errors.New("已有同名供应商，请更换名称")
		}
		if id == "" {
			s.ID = rand.Text()
			_, err := tx.Exec("INSERT INTO suppliers(id,body) VALUES(?,?)", s.ID, modhost.Encode(s))
			return err
		}
		previous, err := scanSupplier(tx.QueryRow("SELECT body FROM suppliers WHERE id=?", id))
		if err != nil {
			return err
		}
		if previous.BaseURL == s.BaseURL {
			s.Catalog, s.OpenAIFallback = previous.Catalog, previous.OpenAIFallback
		}
		if err := supplierUsage(tx, id, s.Endpoints()); err != nil {
			return err
		}
		return tx.QueryRow("UPDATE suppliers SET body=? WHERE id=? RETURNING id", modhost.Encode(s), id).Scan(&s.ID)
	})
	return b.supplierInfo(s), err
}

type SupplierConfig struct {
	agent.Supplier
	APIKey string `json:"apiKey"`
}

// 先落库再查询模型。密钥只写入密钥文件，不随供应商记录或模型目录返回。
func (b *Agents) ConfigureSupplier(ctx context.Context, id string, input SupplierConfig) (SupplierInfo, error) {
	key := strings.TrimSpace(input.APIKey)
	if key != "" && strings.TrimSpace(input.KeyEnv) == "" {
		input.KeyEnv = "SUPPLIER_" + strings.ToUpper(rand.Text())
	}
	saved, err := b.SaveSupplier(id, input.Supplier)
	if err != nil {
		return saved, err
	}
	if key != "" {
		if _, err := b.SetKey(saved.KeyEnv, key, false); err != nil {
			saved.RefreshError = "未能保存密钥，请在系统设置中配置后刷新模型"
			return saved, nil
		}
		saved.MissingKey = false
	}
	if saved.BaseURL == "" || saved.MissingKey {
		return saved, err
	}
	updated, err := b.RefreshSupplierModels(ctx, saved.ID)
	if err != nil {
		saved.RefreshError = err.Error()
		return saved, nil
	}
	return updated, nil
}

func (b *Agents) RefreshSupplierModels(ctx context.Context, id string) (SupplierInfo, error) {
	s, err := scanSupplier(b.DB.QueryRow("SELECT body FROM suppliers WHERE id=?", id))
	if err != nil {
		return SupplierInfo{}, err
	}
	models, err := s.FetchModels(ctx, *b.Credentials.Load())
	if err != nil {
		return SupplierInfo{}, err
	}
	// 请求期间不占用数据库事务，只更新目录及其版本路径，保留用户正在调整的模型和绑定。
	err = b.Update(func(tx *sql.Tx) error {
		var err error
		s, err = scanSupplier(tx.QueryRow(`UPDATE suppliers SET body=json_set(body,'$.catalog',json(?),'$.openaiFallback',json(?))
			WHERE id=? AND json_extract(body,'$.baseUrl')=? RETURNING body`, modhost.Encode(models), modhost.Encode(s.OpenAIFallback), id, s.BaseURL))
		return err
	})
	return b.supplierInfo(s), err
}

// 调整模型参数不需要重新请求供应商。
func (b *Agents) SaveSupplierModels(id, defaultModel string, models []agent.Model) (SupplierInfo, error) {
	var s agent.Supplier
	err := b.Update(func(tx *sql.Tx) error {
		var err error
		s, err = scanSupplier(tx.QueryRow("SELECT body FROM suppliers WHERE id=?", id))
		if err != nil {
			return err
		}
		if s.BaseURL == "" {
			return errors.New("请先编辑并保存统一接口地址")
		}
		s.Models, s.DefaultModel = models, defaultModel
		if err = s.Validate(); err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE suppliers SET body=? WHERE id=?", modhost.Encode(s), id)
		return err
	})
	return b.supplierInfo(s), err
}

func (b *Agents) RemoveSupplier(id string) error {
	return b.Update(func(tx *sql.Tx) error {
		if err := supplierUsage(tx, id, nil); err != nil {
			return err
		}
		return tx.QueryRow("DELETE FROM suppliers WHERE id=? RETURNING id", id).Scan(&id)
	})
}

func (b *Agents) SetDefaultSupplier(client, id string) error {
	if len(agent.Protocols(client)) == 0 {
		return modhost.ErrMissing
	}
	if id != "" && id != "native" {
		return b.ApplySupplier(id, SupplierTargets{Clients: []string{client}})
	}
	return b.Update(func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM agent_defaults WHERE provider=?", client)
		return err
	})
}

type SupplierTargets struct {
	Clients  []string `json:"clients,omitempty"`
	Profiles []string `json:"profiles,omitempty"`
	Model    *string  `json:"model,omitempty"`
}

// 应用时只修改默认供应商和指定配置的引用，保留指令、启动方案及扩展。
func (b *Agents) ApplySupplier(id string, targets SupplierTargets) error {
	if len(targets.Clients)+len(targets.Profiles) == 0 {
		return errors.New("请选择要应用的客户端或代理配置")
	}
	return b.Update(func(tx *sql.Tx) error {
		s, err := scanSupplier(tx.QueryRow(supplierBindingSQL, id))
		if err != nil {
			return err
		}
		endpoints := s.Endpoints()
		for _, client := range targets.Clients {
			if _, ok := endpoints[client]; !ok {
				return fmt.Errorf("供应商「%s」不支持 %s", s.Name, client)
			}
			if _, err := tx.Exec(`INSERT INTO agent_defaults(provider,supplier_id) VALUES(?,?)
				ON CONFLICT(provider) DO UPDATE SET supplier_id=excluded.supplier_id`, client, id); err != nil {
				return err
			}
		}
		for _, pid := range targets.Profiles {
			p, err := LoadProfile(tx, pid)
			if err != nil {
				return err
			}
			client, _ := p.Value["provider"].(string)
			if _, ok := endpoints[client]; !ok {
				return fmt.Errorf("代理配置「%s」使用的客户端与该供应商不兼容", p.Name)
			}
			p.Value["supplierId"] = id
			if targets.Model != nil {
				p.Value["model"] = strings.TrimSpace(*targets.Model)
			}
			if _, err := tx.Exec("UPDATE agent_profiles SET value_json=?,updated_at=? WHERE id=?", modhost.Encode(p.Value), time.Now().UnixMilli(), pid); err != nil {
				return err
			}
		}
		return nil
	})
}
