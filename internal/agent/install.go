package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

var clients = []struct {
	id, name, pkg, key string
}{
	{"codex", "Codex", "@openai/codex", "CODEX_API_KEY"},
	{"claude", "Claude Code", "@anthropic-ai/claude-code", "ANTHROPIC_API_KEY"},
	{"gemini", "Gemini CLI", "@google/gemini-cli", "GEMINI_API_KEY"},
	{"opencode", "OpenCode", "opencode-ai", "OPENAI_API_KEY"},
}

func ClientPackage(id string) string {
	for _, c := range clients {
		if c.id == id {
			return c.pkg
		}
	}
	return ""
}

func ClientKey(id string) string {
	for _, c := range clients {
		if c.id == id {
			return c.key
		}
	}
	return ""
}

// 每个托管客户端占用独立前缀。显式路径仍由启动方案决定。
type Installer struct{ Dir string }

type Installed struct {
	Version    string `json:"version"`
	Executable string `json:"executable"`
	Node       string `json:"node,omitempty"`
}

func installed(dir, id string) *Installed {
	pkg := filepath.Join(dir, "node_modules", ClientPackage(id))
	data, err := os.ReadFile(filepath.Join(pkg, "package.json"))
	if err != nil {
		return nil
	}
	var meta struct {
		Version string
		Bin     map[string]string
	}
	if json.Unmarshal(data, &meta) != nil || meta.Version == "" {
		return nil
	}
	path := filepath.Join(dir, "node_modules", ".bin", id)
	if runtime.GOOS == "windows" {
		// Go 不能直接执行 npm 在 Windows 生成的 .cmd，使用包里声明的入口。
		if meta.Bin[id] == "" {
			return nil
		}
		path = filepath.Join(pkg, meta.Bin[id])
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	return &Installed{Version: meta.Version, Executable: path}
}

func (in Installer) Detect(a *Agent) {
	if ClientPackage(a.ID) == "" {
		return
	}
	a.Managed = installed(filepath.Join(in.Dir, a.ID), a.ID)
	if a.Managed != nil {
		a.Managed.Node = in.NodePath()
		a.Executable, a.Available = a.Managed.Executable, true
	}
}

func (in Installer) NodePath() string {
	node := privateNode(filepath.Join(in.Dir, "node")).node
	if _, err := os.Stat(node); err == nil {
		return node
	}
	return ""
}

func nodeEnv(env []string, node string) []string {
	if node == "" {
		return env
	}
	return append(env, "PATH="+filepath.Dir(node)+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func clientCommand(ctx context.Context, executable, node string, args ...string) *exec.Cmd {
	if runtime.GOOS == "windows" && strings.HasSuffix(executable, ".js") {
		return exec.CommandContext(ctx, cmp.Or(node, "node"), append([]string{executable}, args...)...)
	}
	return exec.CommandContext(ctx, executable, args...)
}

var releaseVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var printedVersion = regexp.MustCompile(`\b[0-9]+\.[0-9]+\.[0-9]+\b`)
var npmErrorCode = regexp.MustCompile(`(?i)npm (?:error|err!) code ([A-Z0-9_]+)`)

func probeVersion(ctx context.Context, executable, node, dir string) (string, error) {
	probe := clientCommand(ctx, executable, node, "--version")
	probe.Dir = dir
	probe.Env = nodeEnv(ChildEnv(), node)
	CancelWithChildren(probe)
	out, err := probe.Output()
	if err != nil {
		return "", err
	}
	version := printedVersion.FindString(string(out))
	if version == "" {
		return "", errors.New("未识别到版本号")
	}
	return version, nil
}

type ClientVersions struct {
	Current  string   `json:"current"`
	Latest   string   `json:"latest"`
	Versions []string `json:"versions"`
	Problem  string   `json:"problem,omitempty"`
}

// 只有用户主动检查版本时才访问 npm 仓库、运行客户端的版本命令。
func Versions(ctx context.Context, a Agent) (ClientVersions, error) {
	v := ClientVersions{Versions: []string{}}
	if a.Managed != nil {
		v.Current = a.Managed.Version
	} else if a.Executable != "" {
		current, err := probeVersion(ctx, a.Executable, "", "")
		if err != nil {
			v.Problem = "无法读取本机版本：" + err.Error()
		}
		v.Current = current
	}
	pkg := ClientPackage(a.ID)
	body, err := fetch(ctx, "https://registry.npmjs.org/"+url.PathEscape(pkg), "application/vnd.npm.install-v1+json")
	if err != nil {
		v.Problem = "无法查询 npm 版本，可直接填写版本号。" + err.Error()
		return v, nil
	}
	defer body.Close()
	var result struct {
		Tags     map[string]string   `json:"dist-tags"`
		Versions map[string]struct{} `json:"versions"`
	}
	if err := json.NewDecoder(body).Decode(&result); err != nil {
		return v, err
	}
	v.Latest = result.Tags["latest"]
	for version := range result.Versions {
		if releaseVersion.MatchString(version) {
			v.Versions = append(v.Versions, version)
		}
	}
	slices.SortFunc(v.Versions, func(a, b string) int {
		left, right := strings.Split(a, "."), strings.Split(b, ".")
		for i := range left {
			x, _ := strconv.Atoi(left[i])
			y, _ := strconv.Atoi(right[i])
			if x != y {
				return cmp.Compare(y, x)
			}
		}
		return 0
	})
	return v, nil
}

func ValidVersion(version string) bool {
	return version == "" || releaseVersion.MatchString(version)
}

func (in Installer) Install(ctx context.Context, id, version string, log func(string)) error {
	pkg := ClientPackage(id)
	if pkg == "" || !ValidVersion(version) {
		return errors.New("请选择客户端和有效版本，例如 1.2.3")
	}
	if err := os.MkdirAll(in.Dir, 0755); err != nil {
		return err
	}
	n, err := in.runtime(ctx, log)
	if err != nil {
		return err
	}
	temp, err := os.MkdirTemp(in.Dir, "."+id+"-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	stage := filepath.Join(temp, "client")
	if err := os.Mkdir(stage, 0755); err != nil {
		return err
	}
	spec := pkg + "@" + cmp.Or(version, "latest")
	log("正在安装 " + spec)
	cmd := n.npmCommand(ctx, "install", "--prefix", stage, "--no-audit", "--no-fund", "--no-save", "--no-package-lock", "--no-progress", spec)
	cmd.Dir = stage
	cmd.Env = nodeEnv(ChildEnv(), n.node)
	var code string
	output := &diagnostics{log: func(message string) {
		if match := npmErrorCode.FindStringSubmatch(message); len(match) > 0 {
			code = match[1]
		}
		log(message)
	}}
	cmd.Stdout, cmd.Stderr = output, output
	CancelWithChildren(cmd)
	if err := cmd.Run(); err != nil {
		switch code {
		case "ENOTCACHED":
			return errors.New("npm 正在离线运行，缓存中没有所需的安装包")
		case "ETARGET", "E404":
			return errors.New("npm 仓库中没有这个版本，请检查版本号")
		case "EAI_AGAIN", "ENOTFOUND", "ECONNRESET", "ETIMEDOUT":
			return errors.New("无法连接 npm 仓库，请检查服务端网络后重试")
		case "ENOSPC":
			return errors.New("磁盘空间不足，请清理空间后重试")
		case "EACCES":
			return errors.New("没有安装权限，请检查数据目录和 npm 缓存的写入权限")
		}
		return fmt.Errorf("npm 安装失败（%s），请查看安装日志", cmp.Or(code, err.Error()))
	}
	log("正在验证客户端能否启动")
	result := installed(stage, id)
	if result == nil || version != "" && result.Version != version {
		return errors.New("安装结果与所选客户端或版本不符")
	}
	if _, err := probeVersion(ctx, result.Executable, n.node, stage); err != nil {
		return fmt.Errorf("无法启动新客户端：%w", err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := activate(stage, filepath.Join(in.Dir, id)); err != nil {
		return err
	}
	log("已安装 " + id + " " + result.Version)
	return nil
}

// 在同一文件系统上切换。只有新安装可用之后才移动原目录。
func activate(stage, dest string) error {
	previous := dest + ".previous"
	err := os.Rename(dest, previous)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if moveErr := os.Rename(stage, dest); moveErr != nil {
		if err == nil {
			return errors.Join(moveErr, os.Rename(previous, dest))
		}
		return moveErr
	}
	if err == nil {
		os.RemoveAll(previous)
	}
	return nil
}

func (in Installer) Uninstall(id string) error {
	if ClientPackage(id) == "" {
		return errors.New("请选择支持的客户端")
	}
	dir := filepath.Join(in.Dir, id)
	if installed(dir, id) == nil {
		return errors.New("只能卸载由看板安装的客户端")
	}
	return os.RemoveAll(dir)
}
