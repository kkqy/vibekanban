package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"

	bp "github.com/kkqy/vibekanban/internal/blueprint"
	"github.com/kkqy/vibekanban/internal/modhost"
	"github.com/kkqy/vibekanban/internal/modules/agents"
	"github.com/kkqy/vibekanban/internal/modules/agents/service"
	"github.com/kkqy/vibekanban/internal/modules/command"
)

type ProjectCommand = command.Spec

type Project = modhost.Project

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
		if err := b.applyProjectOptions(tx, &p, patch, false); err != nil {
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

func (b *Board) applyProjectOptions(q queryer, p *Project, patch object, restoring bool) error {
	agentEnabled := b.ModuleEnabled(agents.ID)
	if v, ok := patch["concurrency"]; ok && agentEnabled {
		if v == nil || json.Unmarshal([]byte(encode(v)), &p.Concurrency) != nil || p.Concurrency < 0 {
			return errors.New("项目并发上限应为非负整数，填 0 表示沿用系统设置")
		}
	}
	if v, ok := patch["description"]; ok {
		p.Description = bp.Text(v)
	}
	if v, ok := patch["commands"]; ok {
		commands, err := command.Parse([]byte(encode(v)))
		if err != nil {
			return err
		}
		// 停用时允许旧表单回传原列表或空数组，备份恢复仍完整保留命令。
		if disabled := b.requireModule(command.ID); disabled == nil || restoring {
			p.Commands = commands
		} else if len(commands) != 0 && !reflect.DeepEqual(commands, p.Commands) {
			return disabled
		}
	}
	if v, ok := patch["defaultProfileId"]; ok && agentEnabled {
		next := bp.Text(v)
		if next != "" && next != p.DefaultProfileID {
			selected, err := service.LoadProfile(q, next)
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
	if p.DefaultProfileID == "" && b.ModuleEnabled(agents.ID) {
		id, err := b.Agents.DefaultProfile(tx, b.settings.Load().DefaultAgent)
		if err != nil {
			return p, err
		}
		p.DefaultProfileID = id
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
