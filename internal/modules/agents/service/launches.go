package service

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/modhost"
)

// 同一客户端共用启动方案。调用取参时选定，后续切换不会改变已发起的请求。
func loadLaunches(q modhost.Queryer, a *agent.Agent, selection string) error {
	var raw []byte
	if err := q.QueryRow(`SELECT coalesce((SELECT settings_json FROM agent_launches WHERE provider=?),'{"activeId":"","items":[]}'),
		coalesce((SELECT supplier_id FROM agent_defaults WHERE provider=?),'')`, a.ID, a.ID).Scan(&raw, &a.DefaultSupplierID); err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &a.Launches); err != nil {
		return err
	}
	switch selection {
	case "native":
		a.Launches.ActiveID = ""
	case "":
	default:
		a.Launches.ActiveID = selection
		if a.Launches.Current().ID == "" {
			return errors.New("找不到已指定的启动方案，请检查代理配置")
		}
	}
	return nil
}

func (b *Agents) ConfiguredProvider(q modhost.Queryer, id, launchID string) (agent.Agent, error) {
	for _, a := range b.Runner.Agents() {
		if a.ID == id {
			err := loadLaunches(q, &a, launchID)
			return a, err
		}
	}
	return agent.Agent{}, modhost.ErrMissing
}

// 保存引用只校验启动方案。展示客户端或准备调用时才检查本机安装和配置路径。
func (b *Agents) DetectProvider(a *agent.Agent) {
	b.Installer.Detect(a)
	a.DetectLaunch()
}

func (b *Agents) Provider(q modhost.Queryer, id, launchID string) (agent.Agent, error) {
	a, err := b.ConfiguredProvider(q, id, launchID)
	if err == nil {
		b.DetectProvider(&a)
	}
	return a, err
}

func (b *Agents) Providers() ([]agent.Agent, error) {
	list := b.Runner.Agents()
	for i := range list {
		if err := loadLaunches(b.DB, &list[i], ""); err != nil {
			return nil, err
		}
		b.DetectProvider(&list[i])
	}
	return list, nil
}

func (b *Agents) defaultAgent(q modhost.Queryer, initial string) (string, error) {
	if id := initial; id != "" {
		return id, nil
	}
	for _, a := range b.Runner.Agents() {
		if err := loadLaunches(q, &a, ""); err != nil {
			return "", err
		}
		b.DetectProvider(&a)
		if a.Available {
			return a.ID, nil
		}
	}
	return "", nil
}

func (b *Agents) SaveLaunches(id string, set agent.LaunchSet) (agent.LaunchSet, error) {
	if !slices.ContainsFunc(b.Runner.Agents(), func(a agent.Agent) bool { return a.ID == id }) {
		return set, modhost.ErrMissing
	}
	if set.Items == nil {
		return set, errors.New("请提供启动方案列表")
	}
	if err := set.Validate(id); err != nil {
		return set, err
	}
	err := b.Update(func(tx *sql.Tx) error {
		var usedBy string
		err := tx.QueryRow(`SELECT name FROM agent_profiles WHERE json_extract(value_json,'$.provider')=?
			AND json_extract(value_json,'$.launchId') NOT IN ('','native') AND json_extract(value_json,'$.launchId') NOT IN
			(SELECT json_extract(value,'$.id') FROM json_each(?)) LIMIT 1`, id, modhost.Encode(set.Items)).Scan(&usedBy)
		if err == nil {
			return errors.New("请先更换代理配置「" + usedBy + "」使用的启动方案")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(`INSERT INTO agent_launches(provider,settings_json) VALUES(?,?)
			ON CONFLICT(provider) DO UPDATE SET settings_json=excluded.settings_json`, id, modhost.Encode(set))
		return err
	})
	return set, err
}
