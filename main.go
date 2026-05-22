package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	configPath := flag.String("config", "config.yaml", "配置文件路径")
	flag.Parse()

	cfg, err := LoadConfig(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载配置失败: %v\n", err)
		os.Exit(1)
	}

	log.Printf("当前模式: %s，共 %d 条隧道", cfg.Mode, len(cfg.Tunnels))

	// 优雅退出
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		log.Println("收到退出信号，正在关闭...")
		os.Exit(0)
	}()

	switch cfg.Mode {
	case "exec":
		RunExecMode(cfg)
	case "native":
		RunNativeMode(cfg)
	default:
		fmt.Fprintf(os.Stderr, "不支持的 mode: %s，请使用 exec 或 native\n", cfg.Mode)
		os.Exit(1)
	}
}
