package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"sync"
	"time"
)

// RunExecMode 调用系统 ssh 命令实现反向端口转发
func RunExecMode(cfg *Config) {
	var wg sync.WaitGroup
	for _, tunnel := range cfg.Tunnels {
		wg.Add(1)
		go func(t Tunnel) {
			defer wg.Done()
			backoff := cfg.RetryInterval
			for {
				err := runExecTunnel(cfg, t)
				if err != nil {
					log.Printf("[exec] 隧道 %s:%d <-> %s:%d (type=%s) 异常: %v，%d 秒后重连...",
						t.LocalHost, t.LocalPort, t.RemoteHost, t.RemotePort, t.Type, err, backoff)
				}
				time.Sleep(time.Duration(backoff) * time.Second)
				if backoff < 120 {
					backoff += cfg.RetryInterval
				}
			}
		}(tunnel)
	}
	wg.Wait()
}

func runExecTunnel(cfg *Config, tunnel Tunnel) error {
	args := []string{
		"-N",
		"-o", "ServerAliveInterval=30",
		"-o", "ServerAliveCountMax=3",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "StrictHostKeyChecking=accept-new",
	}

	if cfg.SSH.PrivateKey != "" {
		args = append(args, "-i", cfg.SSH.PrivateKey)
	}

	if tunnel.Type == "local" {
		// 本地转发: 将远程服务器自身的端口映射到本地
		forward := fmt.Sprintf("%s:%d:127.0.0.1:%d", tunnel.LocalHost, tunnel.LocalPort, tunnel.RemotePort)
		args = append(args, "-L", forward)
	} else {
		// 远程转发: 将本地端口映射到远程服务器
		forward := fmt.Sprintf("%s:%d:%s:%d", tunnel.RemoteHost, tunnel.RemotePort, tunnel.LocalHost, tunnel.LocalPort)
		args = append(args, "-R", forward)
	}

	if cfg.SSH.Password != "" {
		// Windows 下可用 plink/sshpass，这里优先期望用密钥
		// 如果只有密码，打印提示
		log.Println("[exec] 警告: exec 模式推荐用 private_key，密码认证请改用 native 模式")
	}

	args = append(args, fmt.Sprintf("%s@%s", cfg.SSH.User, cfg.SSH.Server))

	cmd := exec.Command("ssh", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if tunnel.Type == "local" {
		log.Printf("[exec] 启动隧道: 本地 %s:%d -> 远程 %s:%d",
			tunnel.LocalHost, tunnel.LocalPort, cfg.SSH.Server, tunnel.RemotePort)
	} else {
		log.Printf("[exec] 启动隧道: 远程 %s:%d -> 本地 %s:%d",
			cfg.SSH.Server, tunnel.RemotePort, tunnel.LocalHost, tunnel.LocalPort)
	}

	return cmd.Run()
}
