package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/modhost"
)

// 列表和导入匹配只解码摘要。旧条目的连接方式保存在 Server 内。
func scanExtensionSummary(s modhost.Scanner) (agent.Summary, error) {
	var ext struct {
		agent.Summary
		Server struct{ Transport string }
	}
	var raw []byte
	if err := s.Scan(&raw); err != nil {
		return ext.Summary, err
	}
	err := json.Unmarshal(raw, &ext)
	ext.Transport = ext.Server.Transport
	return ext.Summary, err
}

func (b *Agents) Extensions() ([]agent.Summary, error) {
	return modhost.Collect(b.DB, "SELECT body FROM extensions ORDER BY id", scanExtensionSummary)
}

func LoadExtension(q modhost.Queryer, id string) (agent.Extension, error) {
	var ext agent.Extension
	var raw []byte
	if err := q.QueryRow("SELECT body FROM extensions WHERE id=?", id).Scan(&raw); err != nil {
		return ext, fmt.Errorf("找不到扩展 %s %w", id, err)
	}
	err := json.Unmarshal(raw, &ext)
	ext.Transport = ext.Server.Transport
	return ext, err
}

func (b *Agents) Import(items []agent.Extension) error {
	return b.Update(func(tx *sql.Tx) error {
		existing, err := modhost.Collect(tx, "SELECT body FROM extensions", scanExtensionSummary)
		if err != nil {
			return err
		}
		byID := map[string]agent.Summary{}
		byName := map[string]agent.Summary{}
		for _, e := range existing {
			byID[e.ID] = e
			byName[e.Kind+":"+e.Name] = e
		}
		for _, item := range items {
			// 先按同类同名匹配。原文件和改名后导出的文件都复用原来的 ID 和启用范围。
			old, ok := byName[item.Kind+":"+item.Name]
			if !ok {
				old, ok = byID[item.ID]
			}
			if ok {
				item.ID, item.Clients = old.ID, old.Clients
				if item.Kind == "mcp" && item.Server.Transport == "sse" && slices.Contains(item.Clients, "codex") {
					return fmt.Errorf("请先为 Codex 停用 %s，Codex 不支持 SSE", item.Name)
				}
			}
			if _, err := tx.Exec("INSERT OR REPLACE INTO extensions(id,body) VALUES(?,?)", item.ID, modhost.Encode(item)); err != nil {
				return err
			}
		}
		return nil
	})
}

func (b *Agents) TestMCP(ctx context.Context, id string) ([]string, error) {
	ext, err := LoadExtension(b.DB, id)
	if err != nil || ext.Kind != "mcp" {
		return nil, errors.New("未找到 MCP 服务")
	}
	return ext.Server.WithKeys(*b.Credentials.Load()).Test(ctx, filepath.Join(b.DataDir, ".tmp"))
}

func (b *Agents) RemoveExtension(id string) error {
	return b.Update(func(tx *sql.Tx) error {
		return tx.QueryRow("DELETE FROM extensions WHERE id=? RETURNING id", id).Scan(&id)
	})
}

// 详情页允许编辑变量引用。原有的请求头和环境变量中的明文值留在服务端。
const KeepValue = "••••••"

var reference = regexp.MustCompile(`^(?:Bearer )?(?:\$\{[A-Za-z_][A-Za-z_0-9]*\}|\{env:[A-Za-z_][A-Za-z_0-9]*\})$`)

func (b *Agents) Extension(id string) (agent.Extension, error) {
	item, err := LoadExtension(b.DB, id)
	if err != nil {
		return item, err
	}
	for _, values := range []map[string]string{item.Server.Env, item.Server.Headers} {
		for k, v := range values {
			if v != "" && !reference.MatchString(v) {
				values[k] = KeepValue
			}
		}
	}
	return item, nil
}

func checkClient(item agent.Extension, client string) error {
	if len(agent.Protocols(client)) == 0 {
		return errors.New("请选择已支持的外部客户端")
	}
	if client == "codex" && item.Server.Transport == "sse" {
		return fmt.Errorf("Codex 不支持 %s 的 SSE 连接", item.Name)
	}
	return nil
}

func (b *Agents) SaveExtension(id string, item agent.Extension) (agent.Summary, error) {
	item.Name = strings.TrimSpace(item.Name)
	item.Description = strings.TrimSpace(item.Description)
	if item.Name == "" {
		return item.Summary, errors.New("请填写扩展名称")
	}
	item.Source = "手动创建"
	item.Dir = ""
	item.ID = id
	item.Transport = ""
	switch item.Kind {
	case "skill":
		item.Server = agent.Server{}
		if strings.TrimSpace(item.Content) == "" {
			return item.Summary, errors.New("请填写技能指令")
		}
	case "mcp":
		item.Content = ""
		s := &item.Server
		s.Name = item.Name
		item.Transport = s.Transport
		switch s.Transport {
		case "stdio":
			s.URL, s.Headers = "", nil
			s.Command = strings.TrimSpace(s.Command)
			if s.Command == "" {
				return item.Summary, errors.New("请填写启动命令")
			}
		case "http", "sse":
			s.Command, s.Args, s.Env, s.Dir = "", nil, nil, ""
			s.URL = strings.TrimSpace(s.URL)
			if s.URL == "" {
				return item.Summary, errors.New("请填写 MCP 服务地址")
			}
		default:
			return item.Summary, errors.New("请选择 MCP 连接方式")
		}
	default:
		return item.Summary, errors.New("请选择 MCP 服务或技能")
	}
	for _, client := range item.Clients {
		if err := checkClient(item, client); err != nil {
			return item.Summary, err
		}
	}
	err := b.Update(func(tx *sql.Tx) error {
		var old agent.Extension
		if id != "" {
			var err error
			old, err = LoadExtension(tx, id)
			if err != nil {
				return err
			}
			if item.Kind != old.Kind {
				return errors.New("不能修改扩展类型")
			}
			item.Source, item.Dir = old.Source, old.Dir
		} else {
			item.ID = item.Kind + ":" + item.Name
		}
		var exists bool
		if err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM extensions WHERE id!=? AND (id=? OR
			(json_extract(body,'$.kind')=? AND json_extract(body,'$.name')=?)))`, id, item.ID, item.Kind, item.Name).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return errors.New("已存在同名扩展，请编辑原有条目或更换名称")
		}
		for _, pair := range [][2]map[string]string{{item.Server.Headers, old.Server.Headers}, {item.Server.Env, old.Server.Env}} {
			for k, v := range pair[0] {
				if v == KeepValue {
					if _, ok := pair[1][k]; !ok {
						return fmt.Errorf("请填写 %s 的值", k)
					}
					pair[0][k] = pair[1][k]
				}
			}
		}
		_, err := tx.Exec(`INSERT INTO extensions(id,body) VALUES(?,?) ON CONFLICT(id) DO UPDATE SET body=excluded.body`, item.ID, modhost.Encode(item))
		return err
	})
	return item.Summary, err
}

type ExtensionSelection struct {
	IDs     []string `json:"ids"`
	Client  string   `json:"client"`
	Enabled bool     `json:"enabled"`
}

// 单行开关和批量启停共用同一个事务，保留其他客户端的选择。
func (b *Agents) SetExtensions(v ExtensionSelection) error {
	if len(agent.Protocols(v.Client)) == 0 {
		return errors.New("请选择已支持的外部客户端")
	}
	if len(v.IDs) == 0 {
		return errors.New("请选择扩展")
	}
	return b.Update(func(tx *sql.Tx) error {
		for _, id := range v.IDs {
			item, err := LoadExtension(tx, id)
			if err != nil {
				return err
			}
			if v.Enabled {
				if err := checkClient(item, v.Client); err != nil {
					return err
				}
				if !slices.Contains(item.Clients, v.Client) {
					item.Clients = append(item.Clients, v.Client)
				}
			} else {
				item.Clients = slices.DeleteFunc(item.Clients, func(id string) bool { return id == v.Client })
			}
			if _, err := tx.Exec("UPDATE extensions SET body=? WHERE id=?", modhost.Encode(item), item.ID); err != nil {
				return err
			}
		}
		return nil
	})
}
