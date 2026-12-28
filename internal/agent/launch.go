package agent

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// 启动方案引用客户端原生配置，登录凭据和会话由客户端管理。
type Launch struct {
	ID           string       `json:"id"`
	Name         string       `json:"name"`
	Executable   string       `json:"executable,omitempty"`
	Config       string       `json:"config,omitempty"`
	Model        string       `json:"model,omitempty"`
	ModelOptions ModelOptions `json:"modelOptions,omitzero"`
}

type LaunchSet struct {
	ActiveID string   `json:"activeId"`
	Items    []Launch `json:"items"`
}

func (s LaunchSet) Current() Launch {
	for _, v := range s.Items {
		if v.ID == s.ActiveID {
			return v
		}
	}
	return Launch{}
}

func (s LaunchSet) Validate(provider string) error {
	ids := map[string]bool{}
	names := map[string]bool{}
	for i := range s.Items {
		v := &s.Items[i]
		v.Name = strings.TrimSpace(v.Name)
		v.Config = strings.TrimSpace(v.Config)
		v.Model = strings.TrimSpace(v.Model)
		if err := v.ModelOptions.Validate(provider); err != nil {
			return fmt.Errorf("启动方案「%s」%w", v.Name, err)
		}
		v.Executable = strings.TrimSpace(v.Executable)
		if v.ID == "" || v.ID == "native" || ids[v.ID] || v.Name == "" || names[v.Name] {
			return fmt.Errorf("第 %d 个启动方案需要唯一的名称和标识", i+1)
		}
		ids[v.ID], names[v.Name] = true, true
		if v.Executable != "" && !filepath.IsAbs(v.Executable) {
			return fmt.Errorf("请为「%s」填写可执行文件的绝对路径，留空自动查找", v.Name)
		}
		if v.Config != "" && provider != "codex" && !filepath.IsAbs(v.Config) {
			return fmt.Errorf("「%s」的原生配置需要使用后端的绝对路径", v.Name)
		}
	}
	if s.ActiveID != "" && !ids[s.ActiveID] {
		return errors.New("请选择现有启动方案或使用客户端默认设置")
	}
	return nil
}

func (a *Agent) DetectLaunch() {
	v := a.Launches.Current()
	if v.Executable != "" {
		path, err := exec.LookPath(v.Executable)
		a.Executable = path
		a.Available = err == nil
		if err != nil {
			a.Problem = "找不到可执行程序或没有执行权限，请检查 " + v.Executable
		}
	} else if !a.Available {
		path, err := exec.LookPath(a.ID)
		a.Executable, a.Available = path, err == nil
	}
	if v.Config == "" || a.ID == "codex" {
		return
	}
	info, err := os.Stat(v.Config)
	if err != nil || a.ID == "gemini" && !info.IsDir() || a.ID != "gemini" && !info.Mode().IsRegular() {
		a.Available = false
		a.Problem = "原生配置路径不可用，请检查 " + v.Config
	}
}
