package agent

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/kkqy/vibekanban/internal/projectcmd"
)

const nodeDist = "https://nodejs.org/dist/"

type nodeRuntime struct {
	node string
	npm  string
}

func privateNode(dir string) nodeRuntime {
	if runtime.GOOS == "windows" {
		return nodeRuntime{filepath.Join(dir, "node.exe"), filepath.Join(dir, "node_modules", "npm", "bin", "npm-cli.js")}
	}
	return nodeRuntime{filepath.Join(dir, "bin", "node"), filepath.Join(dir, "lib", "node_modules", "npm", "bin", "npm-cli.js")}
}

func (n nodeRuntime) npmCommand(ctx context.Context, args ...string) *exec.Cmd {
	if strings.HasSuffix(n.npm, ".js") {
		return exec.CommandContext(ctx, n.node, append([]string{n.npm}, args...)...)
	}
	return exec.CommandContext(ctx, n.npm, args...)
}

// 检测只在安装时进行。已下载的运行环境由所有托管客户端复用。
func (in Installer) runtime(ctx context.Context, log func(string)) (nodeRuntime, error) {
	dest := filepath.Join(in.Dir, "node")
	n := privateNode(dest)
	if _, err := os.Stat(n.node); err != nil {
		n.node, _ = exec.LookPath("node")
		n.npm, _ = exec.LookPath("npm")
		if runtime.GOOS == "windows" && n.npm != "" {
			n.npm = privateNode(filepath.Dir(n.npm)).npm
		}
	}
	if n.node != "" && n.npm != "" {
		probe := exec.CommandContext(ctx, n.node, "--version")
		probe.Env = projectcmd.ChildEnv()
		v, err := probe.Output()
		major, _, _ := strings.Cut(strings.TrimPrefix(string(v), "v"), ".")
		if num, _ := strconv.Atoi(major); err == nil && num >= 20 {
			npm := n.npmCommand(ctx, "--version")
			npm.Env = projectcmd.ChildEnv()
			if ver, err := npm.Output(); err == nil {
				log("使用 Node.js " + strings.TrimSpace(string(v)) + " 和 npm " + strings.TrimSpace(string(ver)))
				return n, nil
			}
		}
	}
	log("未找到可用的 Node.js 20+ 和 npm，准备独立运行环境")
	if err := installNode(ctx, nodeDist, dest, log); err != nil {
		return nodeRuntime{}, fmt.Errorf("准备 Node.js 失败：%w", err)
	}
	return privateNode(dest), nil
}

func fetch(ctx context.Context, url, accept string) (io.ReadCloser, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if accept != "" {
		r.Header.Set("Accept", accept)
	}
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("下载 %s 失败，%s", url, resp.Status)
	}
	return resp.Body, nil
}

func installNode(ctx context.Context, base, dest string, log func(string)) error {
	platform := runtime.GOOS
	ext := ".tar.gz"
	if platform == "windows" {
		platform, ext = "win", ".zip"
	}
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	suffix := "-" + platform + "-" + arch + ext
	manifest, err := fetch(ctx, base+"latest-v24.x/SHASUMS256.txt", "")
	if err != nil {
		return err
	}
	defer manifest.Close()
	var file, hash string
	scan := bufio.NewScanner(manifest)
	for scan.Scan() {
		fields := strings.Fields(scan.Text())
		if len(fields) == 2 && strings.HasPrefix(fields[1], "node-v24.") && strings.HasSuffix(fields[1], suffix) {
			hash, file = fields[0], fields[1]
			break
		}
	}
	if err := scan.Err(); err != nil {
		return err
	}
	if file == "" {
		return fmt.Errorf("当前平台 %s/%s 没有独立运行环境，请先安装 Node.js 和 npm", platform, arch)
	}
	version := strings.TrimSuffix(strings.TrimPrefix(file, "node-"), suffix)
	log("正在下载 Node.js " + version)
	body, err := fetch(ctx, base+version+"/"+file, "")
	if err != nil {
		return err
	}
	defer body.Close()
	stage, err := os.MkdirTemp(filepath.Dir(dest), ".node-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	archive := filepath.Join(stage, "archive")
	f, err := os.Create(archive)
	if err != nil {
		return err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), body)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != hash {
		return errors.New("Node.js 下载文件的 SHA-256 校验不通过，请重试")
	}
	log("校验通过，正在解压 Node.js 和 npm")
	dir := filepath.Join(stage, "runtime")
	if err := extractNode(ctx, archive, dir, ext); err != nil {
		return err
	}
	n := privateNode(dir)
	probe := n.npmCommand(ctx, "--version")
	probe.Env = projectcmd.ChildEnv()
	if err := probe.Run(); err != nil {
		return fmt.Errorf("独立运行环境无法启动：%w", err)
	}
	return activate(dir, dest)
}

// 官方包只取 node 和 npm 的普通文件。直接调用 npm-cli.js，无需还原软链接。
func extractNode(ctx context.Context, archive, dest, ext string) error {
	save := func(name string, src io.Reader) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, rel, _ := strings.Cut(name, "/")
		binary := rel == "bin/node" || rel == "node.exe"
		if !binary && !strings.HasPrefix(rel, "lib/node_modules/npm/") && !strings.HasPrefix(rel, "node_modules/npm/") {
			return nil
		}
		path, err := filepath.Localize(rel)
		if err != nil {
			return err
		}
		path = filepath.Join(dest, path)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if binary {
			mode = 0755
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(f, src)
		return err
	}
	if ext == ".zip" {
		z, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer z.Close()
		for _, file := range z.File {
			if !file.Mode().IsRegular() {
				continue
			}
			r, err := file.Open()
			if err != nil {
				return err
			}
			err = save(file.Name, r)
			r.Close()
			if err != nil {
				return err
			}
		}
		return nil
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	t := tar.NewReader(gz)
	for {
		head, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if head.Typeflag == tar.TypeReg {
			if err := save(head.Name, t); err != nil {
				return err
			}
		}
	}
}
