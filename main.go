package main

import (
	"cmp"
	"context"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/kkqy/vibekanban/internal/agent"
	"github.com/kkqy/vibekanban/internal/board"
)

var version = "dev"

type config struct {
	board.Config
	Addr     string
	User     string
	Password string
	Runner   agent.Runner
}

func readConfig() (config, error) {
	var cfg config
	cfg.Addr = cmp.Or(os.Getenv("VK_ADDR"), "127.0.0.1:8080")
	cfg.User, cfg.Password = os.Getenv("VK_USERNAME"), os.Getenv("VK_PASSWORD")
	var err error
	cfg.DataDir, err = filepath.Abs(cmp.Or(os.Getenv("VK_DATA_DIR"), "data"))
	if err != nil {
		return cfg, err
	}
	cfg.Runner.TempDir = filepath.Join(cfg.DataDir, ".tmp")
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
