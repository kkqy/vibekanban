package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/kkqy/vibekanban/internal/agent"
	bp "github.com/kkqy/vibekanban/internal/blueprint"
)

type ProjectCommand struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Program   string   `json:"program"`
	Args      []string `json:"args"`
	Directory string   `json:"directory,omitempty"`
	Timeout   int      `json:"timeout,omitempty"`
}

type Project struct {
	Commands         []ProjectCommand `json:"commands"`
	ID               string           `json:"id"`
	Name             string           `json:"name"`
	Path             string           `json:"path"`
	Description      string           `json:"description"`
	Concurrency      int              `json:"concurrency"`
	DefaultProfileID string           `json:"defaultProfileId,omitempty"`
}

type Profile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Value object `json:"value"`
}

func scanProfile(s scanner) (Profile, error) {
	var p Profile
	var raw []byte
	if err := s.Scan(&p.ID, &p.Name, &raw); err != nil {
		return p, err
	}
	err := json.Unmarshal(raw, &p.Value)
	return p, err
}

func (b *Board) Profiles() ([]Profile, error) {
	return collect(b.db, "SELECT id,name,value_json FROM agent_profiles ORDER BY name,id", scanProfile)
}

func profile(q queryer, id string) (Profile, error) {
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
func agentModelOptions(value object) (agent.ModelOptions, error) {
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

func (b *Board) SaveProfile(id string, p Profile) (Profile, error) {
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
	options, err := agentModelOptions(p.Value)
	if err != nil {
		return p, err
	}
	if options == (agent.ModelOptions{}) {
		delete(p.Value, "modelOptions")
	} else {
		p.Value["modelOptions"] = bp.Decode[object](options)
	}
	p.ID = id
	err = b.update(func(tx *sql.Tx) error {
		client := bp.Text(p.Value["provider"])
		if supplier := bp.Text(p.Value["supplierId"]); supplier != "" && supplier != "native" {
			if _, err := scanConnection(tx.QueryRow(supplierBindingSQL, supplier), client, "", options); err != nil {
				return err
			}
		}
		for _, id := range bp.Decode[[]string](p.Value["mcpIds"]) {
			item, err := extension(tx, id)
			if err != nil || item.Kind != "mcp" {
				return fmt.Errorf("未找到 MCP 服务 %s，请更新选择", id)
			}
			if err := checkClient(item, client); err != nil {
				return err
			}
		}
		if launch := bp.Text(p.Value["launchId"]); launch != "" {
			if _, err := b.configuredProvider(tx, client, launch); err != nil {
				return err
			}
		}
		if id == "" {
			p.ID = uid()
			_, err := tx.Exec("INSERT INTO agent_profiles VALUES(?,?,?,?)", p.ID, p.Name, encode(p.Value), now())
			return err
		}
		return tx.QueryRow("UPDATE agent_profiles SET name=?,value_json=?,updated_at=? WHERE id=? RETURNING id", p.Name, encode(p.Value), now(), p.ID).Scan(&p.ID)
	})
	return p, err
}

const projectSQL = "SELECT id,name,path,description,coalesce(default_profile_id,''),commands_json,concurrency FROM projects"

func scanProject(s scanner) (Project, error) {
	var p Project
	var commands []byte
	if err := s.Scan(&p.ID, &p.Name, &p.Path, &p.Description, &p.DefaultProfileID, &commands, &p.Concurrency); err != nil {
		return p, err
	}
	err := json.Unmarshal(commands, &p.Commands)
	return p, err
}

func project(q queryer, id string) (Project, error) {
	return scanProject(q.QueryRow(projectSQL+" WHERE id=?", id))
}
func (b *Board) Project(id string) (Project, error) { return project(b.db, id) }
func (b *Board) Projects() ([]Project, error) {
	return collect(b.db, projectSQL+" ORDER BY created_at,id", scanProject)
}

func (b *Board) projectDir(path string) (string, error) {
	if path == "" {
		return "", errors.New("请填写项目目录")
	}
	dir := b.projectPath(path)
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("项目目录不可用，请确认后端可以访问 %s", dir)
	}
	return dir, nil
}

func (b *Board) SaveProject(id string, patch object) (Project, error) {
	if id == "" {
		return b.CreateProject(b.ctx, patch)
	}
	var p Project
	err := b.update(func(tx *sql.Tx) error {
		current, err := project(tx, id)
		if err != nil {
			return err
		}
		p = current
		if v, ok := patch["name"]; ok {
			p.Name = strings.TrimSpace(bp.Text(v))
			if p.Name == "" {
				return errors.New("请填写项目名称")
			}
		}
		if v, ok := patch["path"]; ok {
			p.Path, err = b.projectDir(bp.Text(v))
			if err != nil {
				return err
			}
		}
		if err := b.checkProjectLocation(tx, current, p); err != nil {
			return err
		}
		if err := applyProjectOptions(tx, &p, patch); err != nil {
			return err
		}
		if current.Path != p.Path {
			var busy bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM runs r JOIN blueprints b ON b.id=r.blueprint_id WHERE b.project_id=? AND "+liveRuns+")", id).Scan(&busy); err != nil {
				return err
			}
			if busy {
				return fmt.Errorf("请等项目内的执行全部结束或停止后再更改目录。%w", ErrConflict)
			}
			// 保留历史关联和调用记录，旧引用即使在改回原目录后也不能再续接。
			if _, err := tx.Exec(`UPDATE sessions SET binding_json=json_set(binding_json,'$.directoryChanged',json('true')) WHERE project_id=?`, id); err != nil {
				return err
			}
		}
		_, err = tx.Exec("UPDATE projects SET name=?,path=?,description=?,default_profile_id=?,commands_json=?,concurrency=?,updated_at=? WHERE id=?", p.Name, p.Path, p.Description, optional(p.DefaultProfileID), encode(p.Commands), p.Concurrency, now(), id)
		return err
	})
	return p, err
}

func applyProjectOptions(q queryer, p *Project, patch object) error {
	if v, ok := patch["concurrency"]; ok {
		if v == nil || json.Unmarshal([]byte(encode(v)), &p.Concurrency) != nil || p.Concurrency < 0 {
			return errors.New("项目并发上限应为非负整数，填 0 表示沿用系统设置")
		}
	}
	if v, ok := patch["description"]; ok {
		p.Description = bp.Text(v)
	}
	if v, ok := patch["commands"]; ok {
		var commands []ProjectCommand
		if err := json.Unmarshal([]byte(encode(v)), &commands); err != nil || commands == nil {
			return errors.New("请检查项目命令的参数和超时时间")
		}
		p.Commands = commands
		ids := map[string]bool{}
		for i := range p.Commands {
			cmd := &p.Commands[i]
			cmd.Name = strings.TrimSpace(cmd.Name)
			cmd.Program = strings.TrimSpace(cmd.Program)
			if cmd.ID == "" {
				cmd.ID = uid()
			}
			if cmd.Name == "" || cmd.Program == "" || cmd.Timeout < 0 || ids[cmd.ID] {
				return fmt.Errorf("请检查第 %d 条项目命令的名称、程序、标识和超时", i+1)
			}
			ids[cmd.ID] = true
		}
	}
	if v, ok := patch["defaultProfileId"]; ok {
		next := bp.Text(v)
		if next != "" && next != p.DefaultProfileID {
			selected, err := profile(q, next)
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("找不到默认代理配置 %s，请先在代理中心检查", next)
			}
			if err != nil {
				return err
			}
			if selected.Value["provider"] == "api" {
				return errors.New("请先在代理中心将此配置更换为外部代理")
			}
		}
		p.DefaultProfileID = next
	}
	return nil
}

func (b *Board) insertProject(tx *sql.Tx, p Project) (Project, error) {
	p.ID = uid()
	ts := now()
	if p.DefaultProfileID == "" {
		provider, err := b.defaultAgent(tx)
		if err != nil {
			return p, err
		}
		if provider != "" {
			settings := object{"provider": provider, "model": "", "instructions": "", "mcpIds": []string{}, "skillIds": []string{}}
			err := tx.QueryRow("SELECT id FROM agent_profiles WHERE value_json=? ORDER BY updated_at LIMIT 1", encode(settings)).Scan(&p.DefaultProfileID)
			if errors.Is(err, sql.ErrNoRows) {
				p.DefaultProfileID = uid()
				name := provider
				for _, client := range b.runner.Agents() {
					if client.ID == provider && client.Name != "" {
						name = client.Name
						break
					}
				}
				_, err = tx.Exec("INSERT INTO agent_profiles VALUES(?,?,?,?)", p.DefaultProfileID, name+" 默认配置", encode(settings), ts)
			}
			if err != nil {
				return p, err
			}
		}
	}
	if p.Commands == nil {
		p.Commands = []ProjectCommand{}
	}
	if err := writeProject(tx, p); err != nil {
		return p, err
	}
	return p, b.installTemplates(tx, p.ID)
}

func writeProject(tx *sql.Tx, p Project) error {
	ts := now()
	_, err := tx.Exec("INSERT INTO projects VALUES(?,?,?,?,?,?,?,?,?)", p.ID, p.Name, p.Path, p.Description, optional(p.DefaultProfileID), ts, ts, encode(p.Commands), p.Concurrency)
	return err
}
