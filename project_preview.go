package main

import (
	"cmp"
	"crypto/rand"
	_ "embed"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/kkqy/vibekanban/internal/board"
)

// 只在独立预览主机上提供，主站的 web 目录嵌入默认跳过下划线开头的文件。
//
//go:embed web/_preview.html
var previewFrame string

type webPreviewInput struct {
	Root   string            `json:"root"`
	Host   string            `json:"host"`
	Drafts map[string]string `json:"drafts"`
}

// 一次预览只对应一个项目目录和一个浏览器标签页的草稿，不写入项目文件。
type previewSite struct {
	project string
	folder  string
	root    string
	drafts  map[string]string
	logout  chan struct{}
	expiry  *time.Timer
}

type webPreviews struct {
	domain string
	mu     sync.Mutex
	sites  map[string]*previewSite
}

func newWebPreviews(domain string) *webPreviews {
	return &webPreviews{
		domain: strings.ToLower(strings.TrimSpace(domain)),
		sites:  make(map[string]*previewSite),
	}
}

// 先限制到项目目录，再限制到网站根目录。站内相对路径和符号链接都按后者解析。
func (s *previewSite) openRoot() (*os.Root, error) {
	project, err := os.OpenRoot(s.folder)
	if err != nil {
		return nil, err
	}
	if s.root == "" {
		return project, nil
	}
	defer project.Close()
	return project.OpenRoot(s.root)
}

const previewLifetime = 30 * time.Minute

func (p *webPreviews) publish(b *board.Board, r *http.Request, input webPreviewInput) (map[string]string, error) {
	domain := p.domain
	if isLocal(r) {
		domain = "localhost"
		if _, port, err := net.SplitHostPort(r.Host); err == nil {
			domain += ":" + port
		}
	} else {
		u, err := url.Parse("//" + domain)
		if err != nil || u.Hostname() == "" || u.Host != domain || u.User != nil || strings.Contains(domain, "*") {
			return nil, errors.New("远程网页预览需要独立域名，请配置 VK_PREVIEW_DOMAIN")
		}
	}
	project, err := b.Project(r.PathValue("projectId"))
	if err != nil {
		return nil, err
	}
	if input.Root != "" && !fs.ValidPath(input.Root) {
		return nil, errors.New("请选择项目内的预览根目录")
	}
	logout, _ := r.Context().Value(logoutKey{}).(chan struct{})
	site := &previewSite{
		project: project.ID, folder: project.Path, root: input.Root,
		drafts: input.Drafts, logout: logout,
	}
	root, err := site.openRoot()
	if err != nil {
		return nil, errors.New("无法打开预览根目录，请重新选择")
	}
	root.Close()

	p.mu.Lock()
	defer p.mu.Unlock()
	host := input.Host
	old := p.sites[host]
	if old != nil && old.project == project.ID && old.folder == project.Path && old.root == input.Root && old.logout == logout {
		old.drafts = input.Drafts
		old.expiry.Reset(previewLifetime)
	} else {
		host = "vk-" + strings.ToLower(rand.Text()) + "." + domain
		site.expiry = time.AfterFunc(previewLifetime, func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			delete(p.sites, host)
		})
		p.sites[host] = site
	}
	return map[string]string{"host": host}, nil
}

// 预览主机只提供静态资源。即使地址已经失效，也不能回落到看板页面或接口。
func (p *webPreviews) handler(app http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		label, domain, _ := strings.Cut(host, ".")
		local := domain == "localhost" || strings.HasPrefix(domain, "localhost:")
		remote := p.domain != "" && domain == p.domain
		if !strings.HasPrefix(label, "vk-") || (!local && !remote) {
			app.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "sandbox allow-scripts allow-same-origin allow-forms allow-downloads")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "网页预览只提供静态文件", http.StatusMethodNotAllowed)
			return
		}
		site, ok := p.lookup(host)
		if !ok || (site.logout == nil && !directLoopback(r)) {
			http.Error(w, "预览已失效，请回到项目文件刷新预览", http.StatusNotFound)
			return
		}
		if r.URL.Path == "/.vk-frame" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, previewFrame)
			return
		}
		site.serve(w, r)
	})
}

func (p *webPreviews) lookup(host string) (previewSite, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	site := p.sites[host]
	if site == nil {
		return previewSite{}, false
	}
	select {
	case <-site.logout:
		site.expiry.Stop()
		delete(p.sites, host)
		return previewSite{}, false
	default:
		site.expiry.Reset(previewLifetime)
		// 发布时整体替换草稿，读取文件时不占用其他站点的锁。
		return *site, true
	}
}

func webAssetType(name string) string {
	switch ext := strings.ToLower(path.Ext(name)); ext {
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".json", ".map":
		return "application/json"
	case ".webmanifest":
		return "application/manifest+json"
	case ".wasm":
		return "application/wasm"
	case ".woff", ".woff2", ".ttf", ".otf":
		return "font/" + ext[1:]
	case ".txt", ".xml", ".csv", ".tsv", ".vtt", ".pdf", ".eot":
		return cmp.Or(mime.TypeByExtension(ext), "application/octet-stream")
	default:
		return mediaType(name)
	}
}

func (s *previewSite) serve(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name != "" && (!fs.ValidPath(strings.TrimSuffix(name, "/")) || strings.Contains(name, "\\") || strings.HasPrefix(name, ".") || strings.Contains(name, "/.")) {
		http.NotFound(w, r)
		return
	}
	root, err := s.openRoot()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	info, err := root.Stat(cmp.Or(strings.TrimSuffix(name, "/"), "."))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if info.IsDir() {
		if !strings.HasSuffix(r.URL.Path, "/") {
			location := url.URL{Path: r.URL.Path + "/", RawQuery: r.URL.RawQuery}
			http.Redirect(w, r, location.String(), http.StatusMovedPermanently)
			return
		}
		index := name + "index.html"
		info, err = root.Stat(index)
		if errors.Is(err, fs.ErrNotExist) {
			index = name + "index.htm"
			info, err = root.Stat(index)
		}
		name = index
	}
	typ := webAssetType(name)
	if err != nil || !info.Mode().IsRegular() || typ == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", typ)
	if text, ok := s.drafts[name]; ok {
		http.ServeContent(w, r, name, time.Time{}, strings.NewReader(text))
		return
	}
	file, err := root.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	http.ServeContent(w, r, name, info.ModTime(), file)
}
