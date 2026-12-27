package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/board"
)

var version = "dev"

type config struct {
	board.Config
	Addr      string
	User      string
	Password  string
	ImportDir string
	Runner    agent.Runner
}

func readConfig() (config, error) {
	var cfg config
	cfg.Addr = cmp.Or(os.Getenv("VK_ADDR"), "127.0.0.1:8080")
	cfg.User, cfg.Password = os.Getenv("VK_USERNAME"), os.Getenv("VK_PASSWORD")
	cfg.DefaultAgent = os.Getenv("VK_DEFAULT_AGENT")
	home, _ := os.UserHomeDir()
	var err error
	cfg.DataDir, err = filepath.Abs(cmp.Or(os.Getenv("VK_DATA_DIR"), "data"))
	if err != nil {
		return cfg, err
	}
	cfg.ProjectsDir, err = filepath.Abs(cmp.Or(os.Getenv("VK_PROJECTS_DIR"), "projects"))
	if err != nil {
		return cfg, err
	}
	cfg.ImportDir, err = filepath.Abs(cmp.Or(os.Getenv("VK_IMPORT_DIR"), home))
	if err != nil {
		return cfg, err
	}
	cfg.Concurrency, err = strconv.Atoi(cmp.Or(os.Getenv("VK_CONCURRENCY"), "3"))
	if err != nil || cfg.Concurrency < 1 {
		return cfg, errors.New("VK_CONCURRENCY 应为正整数")
	}
	cfg.Timeout, err = time.ParseDuration(cmp.Or(os.Getenv("VK_TIMEOUT"), "30m"))
	if err != nil || cfg.Timeout <= 0 {
		return cfg, errors.New("VK_TIMEOUT 应为正时长，例如 30m 或 2h")
	}
	cfg.Runner.TempDir = filepath.Join(cfg.DataDir, ".tmp")
	if cfg.DefaultAgent == "api" {
		return cfg, errors.New("已移除内置代理，请取消 VK_DEFAULT_AGENT=api 或改为 codex、claude、gemini、opencode")
	}
	if cfg.DefaultAgent != "" {
		for _, a := range cfg.Runner.Agents() {
			if a.ID == cfg.DefaultAgent {
				return cfg, nil
			}
		}
		return cfg, fmt.Errorf("未知的 VK_DEFAULT_AGENT %q", cfg.DefaultAgent)
	}
	return cfg, nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := readConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	b, err := board.Open(ctx, cfg.Config, cfg.Runner)
	if err != nil {
		return err
	}
	defer b.Close()
	server := &http.Server{
		Handler:     newHandler(cfg, b),
		BaseContext: func(net.Listener) context.Context { return ctx },
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	log.Printf("VibeKanban %s 正在监听 http://%s，数据目录 %s", version, listener.Addr(), cfg.DataDir)
	if cfg.User == "" || cfg.Password == "" {
		log.Print("未设置完整的 VK_USERNAME 和 VK_PASSWORD，仅允许本机访问")
	}
	select {
	case <-ctx.Done():
		return server.Shutdown(context.Background())
	case err := <-done:
		return err
	}
}
