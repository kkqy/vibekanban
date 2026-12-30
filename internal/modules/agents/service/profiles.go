package service

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
)

type Profile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Value object `json:"value"`
}

func scanProfile(s modhost.Scanner) (Profile, error) {
	var p Profile
	var raw []byte
	if err := s.Scan(&p.ID, &p.Name, &raw); err != nil {
		return p, err
	}
	err := json.Unmarshal(raw, &p.Value)
	return p, err
}

func (b *Agents) Profiles() ([]Profile, error) {
	return modhost.Collect(b.DB, "SELECT id,name,value_json FROM agent_profiles ORDER BY name,id", scanProfile)
}

func LoadProfile(q modhost.Queryer, id string) (Profile, error) {
	if id == "" {
		return Profile{}, errors.New("尚未选择项目默认代理，请先在项目设置中选择代理")
	}
	p, err := scanProfile(q.QueryRow("SELECT id,name,value_json FROM agent_profiles WHERE id=?", id))
	if err != nil {
		return p, fmt.Errorf("无法读取代理配置 %s %w", id, err)
	}
	return p, nil
}

// 代理值既可来自已保存的配置，也可由蓝图常量、连线或表单直接提供。
func ModelOptions(value object) (agent.ModelOptions, error) {
	var options agent.ModelOptions
	raw, ok := value["modelOptions"]
	if !ok {
		return options, nil
	}
	data, err := json.Marshal(raw)
	if raw == nil || err != nil || json.Unmarshal(data, &options) != nil {
		return options, errors.New("模型设置应为对象，选项值应为文本")
	}
	err = options.Validate(bp.Text(value["provider"]))
	return options, err
}

func (b *Agents) SaveProfile(id string, p Profile) (Profile, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, errors.New("请填写配置名称")
	}
	if p.Value["provider"] == "api" {
		return p, errors.New("已移除内置代理，请选择外部代理")
	}
	if d := (bp.Catalog{}).Check("agent", p.Value); d != nil {
		return p, d
	}
	for _, key := range []string{"supplierId", "launchId"} {
		if v, ok := p.Value[key]; ok {
			if _, valid := v.(string); !valid {
				return p, errors.New("请选择有效的供应商和启动方案")
			}
		}
	}
	for _, key := range []string{"mcpOnly", "skillOnly"} {
		if v, ok := p.Value[key]; ok {
			if _, valid := v.(bool); !valid {
				return p, errors.New("请确定是否继承客户端扩展")
			}
		}
	}
	options, err := ModelOptions(p.Value)
	if err != nil {
		return p, err
	}
	if options == (agent.ModelOptions{}) {
		delete(p.Value, "modelOptions")
	} else {
		p.Value["modelOptions"] = bp.Decode[object](options)
	}
	p.ID = id
	err = b.Update(func(tx *sql.Tx) error {
		client := bp.Text(p.Value["provider"])
		if supplier := bp.Text(p.Value["supplierId"]); supplier != "" && supplier != "native" {
			if _, err := scanConnection(tx.QueryRow(supplierBindingSQL, supplier), client, "", options); err != nil {
				return err
			}
		}
		for _, id := range bp.Decode[[]string](p.Value["mcpIds"]) {
			item, err := LoadExtension(tx, id)
			if err != nil || item.Kind != "mcp" {
				return fmt.Errorf("未找到 MCP 服务 %s，请更新选择", id)
			}
			if err := checkClient(item, client); err != nil {
				return err
			}
		}
		if launch := bp.Text(p.Value["launchId"]); launch != "" {
			if _, err := b.ConfiguredProvider(tx, client, launch); err != nil {
				return err
			}
		}
		if id == "" {
			p.ID = rand.Text()
			_, err := tx.Exec("INSERT INTO agent_profiles VALUES(?,?,?,?)", p.ID, p.Name, modhost.Encode(p.Value), time.Now().UnixMilli())
			return err
		}
		return tx.QueryRow("UPDATE agent_profiles SET name=?,value_json=?,updated_at=? WHERE id=? RETURNING id", p.Name, modhost.Encode(p.Value), time.Now().UnixMilli(), p.ID).Scan(&p.ID)
	})
	return p, err
}

// DefaultProfile 复用或创建新项目的默认代理，与项目在同一事务内提交。
func (b *Agents) DefaultProfile(tx *sql.Tx, initial string) (string, error) {
	ts := time.Now().UnixMilli()
	var id string
	provider, err := b.defaultAgent(tx, initial)
	if err != nil {
		return "", err
	}
	if provider != "" {
		settings := object{"provider": provider, "model": "", "instructions": "", "mcpIds": []string{}, "skillIds": []string{}}
		err := tx.QueryRow("SELECT id FROM agent_profiles WHERE value_json=? ORDER BY updated_at LIMIT 1", modhost.Encode(settings)).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			id = rand.Text()
			name := provider
			for _, client := range b.Runner.Agents() {
				if client.ID == provider && client.Name != "" {
					name = client.Name
					break
				}
			}
			_, err = tx.Exec("INSERT INTO agent_profiles VALUES(?,?,?,?)", id, name+" 默认配置", modhost.Encode(settings), ts)
		}
		if err != nil {
			return "", err
		}
	}
	return id, nil
}
