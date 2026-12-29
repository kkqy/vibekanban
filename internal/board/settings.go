package board

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
)

// 每次保存完整替换一份设置。调度和取参只读当前快照，已启动的调用沿用原参数。
type Settings struct {
	ChainLimit    int    `json:"chainLimit"`
	RetentionDays int    `json:"retentionDays"`
	ProjectsDir   string `json:"projectsDir"`
	ImportDir     string `json:"importDir"`
	DefaultAgent  string `json:"defaultAgent"`
	Concurrency   int    `json:"concurrency"`
	Timeout       string `json:"timeout"`
	limit         time.Duration
}

func (s Settings) chainLimit() int { return cmp.Or(s.ChainLimit, 100) }

func (s *Settings) normalize() error {
	if s.ChainLimit < 0 || s.RetentionDays < 0 {
		return errors.New("事件链上限和保留天数不能为负数")
	}
	if s.Concurrency < 1 {
		return errors.New("并发上限必须是正整数")
	}
	s.Timeout = strings.TrimSpace(s.Timeout)
	limit, err := time.ParseDuration(s.Timeout)
	if err != nil || limit <= 0 {
		return errors.New("调用时限应为正时长，例如 30m 或 2h")
	}
	s.limit = limit
	for _, dir := range []*string{&s.ProjectsDir, &s.ImportDir} {
		if strings.TrimSpace(*dir) == "" {
			return errors.New("请填写项目目录和导入目录")
		}
		*dir, err = filepath.Abs(strings.TrimSpace(*dir))
		if err != nil {
			return err
		}
	}
	if s.DefaultAgent != "" && len(agent.Protocols(s.DefaultAgent)) == 0 {
		return errors.New("请选择有效的默认客户端")
	}
	return nil
}

func loadSettings(dataDir string) (Settings, agent.Keys, error) {
	var s Settings
	keys := agent.Keys{}
	data, err := os.ReadFile(filepath.Join(dataDir, "settings.json"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		// 兼容旧部署。首次保存后台设置后，环境变量不会再覆盖它们。
		home, _ := os.UserHomeDir()
		s.ProjectsDir = cmp.Or(os.Getenv("VK_PROJECTS_DIR"), "projects")
		s.ImportDir = cmp.Or(os.Getenv("VK_IMPORT_DIR"), home, ".")
		s.DefaultAgent = os.Getenv("VK_DEFAULT_AGENT")
		s.Concurrency, _ = strconv.Atoi(cmp.Or(os.Getenv("VK_CONCURRENCY"), "3"))
		s.Timeout = cmp.Or(os.Getenv("VK_TIMEOUT"), "30m")
	case err != nil:
		return s, nil, err
	default:
		if err := json.Unmarshal(data, &s); err != nil {
			return s, nil, fmt.Errorf("读取 settings.json 失败 %w", err)
		}
	}
	if err := s.normalize(); err != nil {
		return s, nil, err
	}
	data, err = os.ReadFile(filepath.Join(dataDir, "credentials.json"))
	if err == nil {
		if json.Unmarshal(data, &keys) != nil || keys == nil {
			return s, nil, errors.New("无法解析 credentials.json，请检查密钥文件")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return s, nil, err
	}
	return s, keys, nil
}

// 临时文件仅供服务账户读写，写完后在同一数据目录内替换。
func (b *Board) saveJSON(name string, value any) error {
	f, err := os.CreateTemp(filepath.Join(b.dataDir, ".tmp"), name+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if name == "credentials.json" {
		if err := setKeyPermissions(f); err != nil {
			f.Close()
			return fmt.Errorf("无法设置密钥文件权限：%w", err)
		}
	}
	err = json.NewEncoder(f).Encode(value)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(b.dataDir, name))
}

func (b *Board) Settings() Settings {
	return *b.settings.Load()
}

func (b *Board) SaveSettings(s Settings) (Settings, error) {
	if err := s.normalize(); err != nil {
		return s, err
	}
	b.mu.Lock()
	if err := b.saveJSON("settings.json", s); err != nil {
		b.mu.Unlock()
		return s, err
	}
	b.settings.Store(&s)
	b.notify(viewChange{global: true})
	b.mu.Unlock()
	return s, nil
}

type KeyStatus struct {
	Name        string `json:"name"`
	Saved       bool   `json:"saved"`
	Environment bool   `json:"environment"`
}

func (b *Board) Keys() ([]KeyStatus, error) {
	names, err := collect(b.db, `SELECT json_extract(body,'$.keyEnv') FROM suppliers
		WHERE json_extract(body,'$.keyEnv') != ''`, scanString)
	if err != nil {
		return nil, err
	}
	keys := *b.keys.Load()
	for _, a := range b.runner.Agents() {
		if name := agent.ClientKey(a.ID); name != "" {
			names = append(names, name)
		}
	}
	names = slices.AppendSeq(names, maps.Keys(keys))
	slices.Sort(names)
	var result []KeyStatus
	for _, name := range slices.Compact(names) {
		result = append(result, KeyStatus{name, keys[name] != "", os.Getenv(name) != ""})
	}
	return result, nil
}

func (b *Board) SetKey(name, value string, remove bool) (KeyStatus, error) {
	if !agent.ValidKeyName(name) {
		return KeyStatus{}, errors.New("请填写有效的密钥名称，例如 TEAM_API_KEY")
	}
	value = strings.TrimSpace(value)
	if !remove && value == "" {
		return KeyStatus{}, errors.New("请填写密钥")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	keys := maps.Clone(*b.keys.Load())
	if remove {
		delete(keys, name)
	} else {
		keys[name] = value
	}
	if err := b.saveJSON("credentials.json", keys); err != nil {
		return KeyStatus{}, err
	}
	b.keys.Store(&keys)
	b.notify(viewChange{global: true})
	return KeyStatus{name, !remove, os.Getenv(name) != ""}, nil
}
