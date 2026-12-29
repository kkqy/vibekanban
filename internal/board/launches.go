package board

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/kkqy/vibekanban/internal/agent"
)

// 同一客户端共用启动方案。调用取参时选定，后续切换不会改变已发起的请求。
func loadLaunches(q queryer, a *agent.Agent, selection string) error {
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

func (b *Board) configuredProvider(q queryer, id, launchID string) (agent.Agent, error) {
	for _, a := range b.runner.Agents() {
		if a.ID == id {
			err := loadLaunches(q, &a, launchID)
			return a, err
		}
	}
	return agent.Agent{}, ErrMissing
}

// 保存引用只校验启动方案。展示客户端或准备调用时才检查本机安装和配置路径。
func (b *Board) detectProvider(a *agent.Agent) {
	b.installer.Detect(a)
	a.DetectLaunch()
}

func (b *Board) provider(q queryer, id, launchID string) (agent.Agent, error) {
	a, err := b.configuredProvider(q, id, launchID)
	if err == nil {
		b.detectProvider(&a)
	}
	return a, err
}

func (b *Board) Providers() ([]agent.Agent, error) {
	list := b.runner.Agents()
	for i := range list {
		if err := loadLaunches(b.db, &list[i], ""); err != nil {
			return nil, err
		}
		b.detectProvider(&list[i])
	}
	return list, nil
}

func (b *Board) defaultAgent(q queryer) (string, error) {
	if id := b.settings.Load().DefaultAgent; id != "" {
		return id, nil
	}
	for _, a := range b.runner.Agents() {
		if err := loadLaunches(q, &a, ""); err != nil {
			return "", err
		}
		b.detectProvider(&a)
		if a.Available {
			return a.ID, nil
		}
	}
	return "", nil
}

func (b *Board) SaveLaunches(id string, set agent.LaunchSet) (agent.LaunchSet, error) {
	if !slices.ContainsFunc(b.runner.Agents(), func(a agent.Agent) bool { return a.ID == id }) {
		return set, ErrMissing
	}
	if set.Items == nil {
		return set, errors.New("请提供启动方案列表")
	}
	if err := set.Validate(id); err != nil {
		return set, err
	}
	err := b.update(func(tx *sql.Tx) error {
		var usedBy string
		err := tx.QueryRow(`SELECT name FROM agent_profiles WHERE json_extract(value_json,'$.provider')=?
			AND json_extract(value_json,'$.launchId') NOT IN ('','native') AND json_extract(value_json,'$.launchId') NOT IN
			(SELECT json_extract(value,'$.id') FROM json_each(?)) LIMIT 1`, id, encode(set.Items)).Scan(&usedBy)
		if err == nil {
			return errors.New("请先更换代理配置「" + usedBy + "」使用的启动方案")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(`INSERT INTO agent_launches(provider,settings_json) VALUES(?,?)
			ON CONFLICT(provider) DO UPDATE SET settings_json=excluded.settings_json`, id, encode(set))
		return err
	})
	return set, err
}
