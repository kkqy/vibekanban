package board

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/modules/agents"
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

func loadSettings(dataDir string) (Settings, error) {
	var s Settings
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
		return s, err
	default:
		if err := json.Unmarshal(data, &s); err != nil {
			return s, fmt.Errorf("读取 settings.json 失败 %w", err)
		}
	}
	if err := s.normalize(); err != nil {
		return s, err
	}
	return s, nil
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
	if !b.ModuleEnabled(agents.ID) {
		current := b.Settings()
		s.DefaultAgent, s.Concurrency, s.ImportDir = current.DefaultAgent, current.Concurrency, current.ImportDir
	}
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
