package agent

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNodeChecksumBeforeActivation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("使用 shell 脚本模拟 Node.js 可执行文件")
	}
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	release := "node-v24.0.1-" + runtime.GOOS + "-" + arch
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, content := range map[string]string{"bin/node": "#!/bin/sh\ntest -f \"$1\" && echo 11.1.0\n", "lib/node_modules/npm/bin/npm-cli.js": "npm", "include/node.h": "头文件"} {
		if err := tw.WriteHeader(&tar.Header{Name: release + "/" + name, Mode: 0644, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest-v24.x/SHASUMS256.txt", "/bad/latest-v24.x/SHASUMS256.txt":
			fmt.Fprintf(w, "%x  %s.tar.gz\n", sha256.Sum256(buf.Bytes()), release)
		case "/v24.0.1/" + release + ".tar.gz":
			w.Write(buf.Bytes())
		case "/bad/v24.0.1/" + release + ".tar.gz":
			w.Write([]byte("未完成的下载"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	dir := filepath.Join(t.TempDir(), "node")
	log := func(s string) { t.Log(s) }
	if err := installNode(t.Context(), server.URL+"/", dir, log); err != nil {
		t.Fatal(err)
	}
	if err := installNode(t.Context(), server.URL+"/bad/", dir, log); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatal("校验失败时不能进入解压阶段", err)
	}
	n := privateNode(dir)
	if err := n.npmCommand(t.Context(), "--version").Run(); err != nil {
		t.Fatal("原有运行环境已损坏", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "include")); !os.IsNotExist(err) {
		t.Fatal("不应安装无关文件")
	}
}

func TestExtractNodeWindowsPackage(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, path := range []string{"node.exe", "node_modules/npm/bin/npm-cli.js", "npm.cmd"} {
		file, err := z.Create("node-v24.0.1-win-arm64/" + path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write([]byte(path)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "node.zip")
	if err := os.WriteFile(archive, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := extractNode(t.Context(), archive, dir, ".zip"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"node.exe", "node_modules/npm/bin/npm-cli.js"} {
		data, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil || string(data) != path {
			t.Fatal(path, err)
		}
	}
}

func TestManagedKeysOverrideOnlySelectedClientAndMCP(t *testing.T) {
	t.Setenv("DOC_TOKEN", "env")
	keys := Keys{"DOC_TOKEN": "saved", "ANTHROPIC_API_KEY": "managed", "CODEX_API_KEY": "other"}
	server := Server{Headers: map[string]string{"Authorization": "Bearer ${DOC_TOKEN}"}}
	resolved, err := server.WithKeys(keys).resolve()
	if err != nil || resolved.Headers["Authorization"] != "Bearer saved" {
		t.Fatal("MCP 没有读取新密钥", err)
	}
	fallback, err := server.resolve()
	if err != nil || fallback.Headers["Authorization"] != "Bearer env" {
		t.Fatal("MCP 原始引用被改写", err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	t.Setenv("ANTHROPIC_API_KEY", "native")
	t.Setenv("CODEX_API_KEY", "")
	dir := t.TempDir()
	exe := filepath.Join(dir, "claude")
	if err := os.WriteFile(exe, []byte(`#!/bin/sh
test -z "$CODEX_API_KEY" || exit 2
test "$ANTHROPIC_API_KEY" = "$EXPECTED" || exit 3
echo '{"type":"result","result":"ok","session_id":"s"}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	req := Request{Agent: "claude", Keys: keys, Launch: Launch{Executable: exe}, Dir: dir, Log: func(string) {}}
	for _, expected := range []string{"managed", "saved", "env"} {
		t.Setenv("EXPECTED", expected)
		if expected != "managed" {
			req.Supplier = Connection{ID: "gateway", KeyEnv: "DOC_TOKEN", Endpoint: Endpoint{BaseURL: "https://example.test"}}
		}
		if expected == "env" {
			req.Keys = nil
		}
		if _, err := (Runner{TempDir: dir}).Run(t.Context(), req); err != nil {
			t.Fatalf("客户端密钥选择错误 %s %v", expected, err)
		}
	}
}
