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
	ProjectsDir  string   `json:"projectsDir"`
	ImportDir    string   `json:"importDir"`
	DefaultAgent string   `json:"defaultAgent"`
	Concurrency  int      `json:"concurrency"`
	Timeout      string   `json:"timeout"`
	Preinstall   []string `json:"preinstall"`
	limit        time.Duration
}

func (s *Settings) normalize() error {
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
	clients := []string{}
	for _, id := range s.Preinstall {
		if len(agent.Protocols(id)) == 0 {
			return fmt.Errorf("不支持预装客户端 %q", id)
		}
		if !slices.Contains(clients, id) {
			clients = append(clients, id)
		}
	}
	s.Preinstall = clients
	return nil
}

func loadSettings(cfg Config) (Settings, agent.Keys, error) {
	var s Settings
	keys := agent.Keys{}
	data, err := os.ReadFile(filepath.Join(cfg.DataDir, "settings.json"))
	switch {
	case errors.Is(err, os.ErrNotExist):
		// 兼容旧部署。首次保存后台设置后，环境变量不会再覆盖它们。
		home, _ := os.UserHomeDir()
		s.ProjectsDir = cmp.Or(cfg.ProjectsDir, os.Getenv("VK_PROJECTS_DIR"), "projects")
		s.ImportDir = cmp.Or(os.Getenv("VK_IMPORT_DIR"), home, ".")
		s.DefaultAgent = cmp.Or(cfg.DefaultAgent, os.Getenv("VK_DEFAULT_AGENT"))
		s.Concurrency = cfg.Concurrency
		if s.Concurrency == 0 {
			s.Concurrency, _ = strconv.Atoi(cmp.Or(os.Getenv("VK_CONCURRENCY"), "3"))
		}
		s.Timeout = cmp.Or(os.Getenv("VK_TIMEOUT"), "30m")
		if cfg.Timeout != 0 {
			s.Timeout = cfg.Timeout.String()
		}
		s.Preinstall = strings.Fields(strings.ReplaceAll(os.Getenv("VK_CLI"), ",", " "))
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
	data, err = os.ReadFile(filepath.Join(cfg.DataDir, "credentials.json"))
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
	f, err := os.CreateTemp(filepath.Join(b.config.DataDir, ".tmp"), name+"-*")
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
	return os.Rename(f.Name(), filepath.Join(b.config.DataDir, name))
}

func (b *Board) Settings() Settings {
	s := *b.settings.Load()
	s.Preinstall = slices.Clone(s.Preinstall)
	return s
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
	previous := b.settings.Swap(&s)
	b.notify()
	b.mu.Unlock()
	b.preinstall(s.Preinstall, previous.Preinstall)
	return b.Settings(), nil
}

type KeyStatus struct {
	Name        string `json:"name"`
	Saved       bool   `json:"saved"`
	Environment bool   `json:"environment"`
}

func (b *Board) Keys() ([]KeyStatus, error) {
	suppliers, err := b.Suppliers()
	if err != nil {
		return nil, err
	}
	keys := *b.keys.Load()
	var names []string
	for _, a := range b.runner.Agents() {
		if name := agent.ClientKey(a.ID); name != "" {
			names = append(names, name)
		}
	}
	for _, supplier := range suppliers {
		if supplier.KeyEnv != "" {
			names = append(names, supplier.KeyEnv)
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
	b.notify()
	return KeyStatus{name, !remove, os.Getenv(name) != ""}, nil
}
