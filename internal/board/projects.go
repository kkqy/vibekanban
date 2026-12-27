package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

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

func (b *Board) SaveProfile(id string, p Profile) (Profile, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" {
		return p, errors.New("请填写配置名称")
	}
	if d := (bp.Catalog{}).Check("agent", p.Value); d != nil {
		return p, d
	}
	p.ID = id
	err := b.update(func(tx *sql.Tx) error {
		if id == "" {
			p.ID = uid()
			_, err := tx.Exec("INSERT INTO agent_profiles VALUES(?,?,?,?)", p.ID, p.Name, encode(p.Value), now())
			return err
		}
		return tx.QueryRow("UPDATE agent_profiles SET name=?,value_json=?,updated_at=? WHERE id=? RETURNING id", p.Name, encode(p.Value), now(), p.ID).Scan(&p.ID)
	})
	return p, err
}

const projectSQL = "SELECT id,name,path,description,coalesce(default_profile_id,''),commands_json FROM projects"

func scanProject(s scanner) (Project, error) {
	var p Project
	var commands []byte
	if err := s.Scan(&p.ID, &p.Name, &p.Path, &p.Description, &p.DefaultProfileID, &commands); err != nil {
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
	if !filepath.IsAbs(path) {
		path = filepath.Join(b.config.ProjectsDir, path)
	}
	dir, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("项目目录不可用，请确认后端可以访问 %s", dir)
	}
	return dir, nil
}

func (b *Board) SaveProject(id string, patch object) (Project, error) {
	var p Project
	if id == "" && patch["managed"] == true {
		if strings.TrimSpace(bp.Text(patch["name"])) == "" {
			return p, errors.New("请填写项目名称")
		}
		dir := filepath.Join(b.config.DataDir, "projects", uid())
		if err := os.MkdirAll(dir, 0755); err != nil {
			return p, err
		}
		patch["path"] = dir
	}
	if path, has := patch["path"]; has || id == "" {
		dir, err := b.projectDir(bp.Text(path))
		if err != nil {
			return p, err
		}
		patch["path"] = dir
	}
	err := b.update(func(tx *sql.Tx) error {
		if id != "" {
			var err error
			p, err = project(tx, id)
			if err != nil {
				return err
			}
		}
		if v, ok := patch["name"]; ok {
			p.Name = strings.TrimSpace(bp.Text(v))
		}
		if p.Name == "" {
			return errors.New("请填写项目名称")
		}
		if v, ok := patch["path"]; ok {
			p.Path = bp.Text(v)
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
			p.DefaultProfileID = bp.Text(v)
			if p.DefaultProfileID != "" {
				if _, err := profile(tx, p.DefaultProfileID); err != nil {
					return err
				}
			}
		}
		if id == "" {
			var err error
			p, err = b.insertProject(tx, p)
			return err
		}
		_, err := tx.Exec("UPDATE projects SET name=?,path=?,description=?,default_profile_id=?,commands_json=?,updated_at=? WHERE id=?", p.Name, p.Path, p.Description, optional(p.DefaultProfileID), encode(p.Commands), now(), id)
		return err
	})
	return p, err
}

func (b *Board) insertProject(tx *sql.Tx, p Project) (Project, error) {
	p.ID = uid()
	ts := now()
	if p.DefaultProfileID == "" {
		if provider := b.defaultAgent(); provider != "" {
			settings := object{"provider": provider, "model": "", "instructions": "", "mcpIds": []string{}, "skillIds": []string{}}
			err := tx.QueryRow("SELECT id FROM agent_profiles WHERE value_json=? ORDER BY updated_at LIMIT 1", encode(settings)).Scan(&p.DefaultProfileID)
			if errors.Is(err, sql.ErrNoRows) {
				p.DefaultProfileID = uid()
				_, err = tx.Exec("INSERT INTO agent_profiles VALUES(?,?,?,?)", p.DefaultProfileID, "默认 · "+provider, encode(settings), ts)
			}
			if err != nil {
				return p, err
			}
		}
	}
	if p.Commands == nil {
		p.Commands = []ProjectCommand{}
	}
	if _, err := tx.Exec("INSERT INTO projects VALUES(?,?,?,?,?,?,?,?)", p.ID, p.Name, p.Path, p.Description, optional(p.DefaultProfileID), ts, ts, encode(p.Commands)); err != nil {
		return p, err
	}
	return p, b.installTemplates(tx, p.ID)
}
