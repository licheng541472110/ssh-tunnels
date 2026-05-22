package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// RunNativeMode 使用纯 Go 的 crypto/ssh 实现反向端口转发
func RunNativeMode(cfg *Config) {
	var wg sync.WaitGroup
	for _, tunnel := range cfg.Tunnels {
		wg.Add(1)
		go func(t Tunnel) {
			defer wg.Done()
			backoff := cfg.RetryInterval
			for {
				err := runNativeTunnel(cfg, t)
				if err != nil {
					log.Printf("[native] 隧道 %s:%d <-> %s:%d (type=%s) 异常: %v，%d 秒后重连...",
						t.LocalHost, t.LocalPort, t.RemoteHost, t.RemotePort, t.Type, err, backoff)
				} else {
					backoff = cfg.RetryInterval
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

func runNativeTunnel(cfg *Config, tunnel Tunnel) error {
	signer, err := loadAuthMethod(cfg)
	if err != nil {
		return fmt.Errorf("加载认证失败: %w", err)
	}

	sshCfg := &ssh.ClientConfig{
		User: cfg.SSH.User,
		Auth: []ssh.AuthMethod{signer},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         10 * time.Second,
	}

	addr := fmt.Sprintf("%s:%d", cfg.SSH.Server, cfg.SSH.Port)
	client, err := ssh.Dial("tcp", addr, sshCfg)
	if err != nil {
		return fmt.Errorf("SSH 连接失败: %w", err)
	}
	defer client.Close()

	done := make(chan struct{})
	defer close(done)

	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
				if err != nil {
					client.Close()
					return
				}
			case <-done:
				return
			}
		}
	}()

	if tunnel.Type == "local" {
		// 本地转发: 监听本地端口，将连接转发到远程
		localAddr := fmt.Sprintf("%s:%d", tunnel.LocalHost, tunnel.LocalPort)
		listener, err := net.Listen("tcp", localAddr)
		if err != nil {
			return fmt.Errorf("本地监听 %s 失败: %w", localAddr, err)
		}
		defer listener.Close()

		log.Printf("[native] 隧道就绪: 本地 %s:%d -> 远程服务器 %s:%d",
			tunnel.LocalHost, tunnel.LocalPort, cfg.SSH.Server, tunnel.RemotePort)

		for {
			localConn, err := listener.Accept()
			if err != nil {
				return fmt.Errorf("接受本地连接失败: %w", err)
			}
			go handleNativeLocalConn(client, localConn, tunnel)
		}
	} else {
		// 远程转发: 在服务端监听远程端口（反向转发）
		remoteAddr := fmt.Sprintf("%s:%d", tunnel.RemoteHost, tunnel.RemotePort)
		listener, err := client.Listen("tcp", remoteAddr)
		if err != nil {
			return fmt.Errorf("远程监听 %s 失败: %w", remoteAddr, err)
		}
		defer listener.Close()

		log.Printf("[native] 隧道就绪: 远程 %s:%d -> 本地 %s:%d",
			cfg.SSH.Server, tunnel.RemotePort, tunnel.LocalHost, tunnel.LocalPort)

		for {
			remoteConn, err := listener.Accept()
			if err != nil {
				return fmt.Errorf("接受远程连接失败: %w", err)
			}
			go handleNativeConn(remoteConn, tunnel)
		}
	}
}

func closeWrite(c net.Conn) {
	if cw, ok := c.(interface{ CloseWrite() error }); ok {
		_ = cw.CloseWrite()
	}
}

func handleNativeConn(remoteConn net.Conn, tunnel Tunnel) {
	defer remoteConn.Close()

	localAddr := fmt.Sprintf("%s:%d", tunnel.LocalHost, tunnel.LocalPort)
	localConn, err := net.DialTimeout("tcp", localAddr, 10*time.Second)
	if err != nil {
		log.Printf("[native] 连接本地 %s 失败: %v", localAddr, err)
		return
	}
	defer localConn.Close()

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		io.Copy(localConn, remoteConn)
		closeWrite(localConn)
	}()
	go func() {
		defer wg.Done()
		io.Copy(remoteConn, localConn)
		closeWrite(remoteConn)
	}()

	wg.Wait()
}

func handleNativeLocalConn(client *ssh.Client, localConn net.Conn, tunnel Tunnel) {
	defer localConn.Close()

	// 固定连接远程服务器自身的端口
	remoteAddr := fmt.Sprintf("127.0.0.1:%d", tunnel.RemotePort)
	remoteConn, err := client.Dial("tcp", remoteAddr)
	if err != nil {
		log.Printf("[native] 连接远程 %s 失败: %v", remoteAddr, err)
		return
	}
	defer remoteConn.Close()

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		io.Copy(localConn, remoteConn)
		closeWrite(localConn)
	}()
	go func() {
		defer wg.Done()
		io.Copy(remoteConn, localConn)
		closeWrite(remoteConn)
	}()

	wg.Wait()
}

func loadAuthMethod(cfg *Config) (ssh.AuthMethod, error) {
	// 优先使用私钥
	if cfg.SSH.PrivateKey != "" {
		key, err := os.ReadFile(cfg.SSH.PrivateKey)
		if err != nil {
			return nil, fmt.Errorf("读取私钥失败: %w", err)
		}
		signer, err := ssh.ParsePrivateKey(key)
		if err != nil {
			return nil, fmt.Errorf("解析私钥失败: %w", err)
		}
		return ssh.PublicKeys(signer), nil
	}

	// 回退到密码
	if cfg.SSH.Password != "" {
		return ssh.Password(cfg.SSH.Password), nil
	}

	return nil, fmt.Errorf("没有可用的认证方式")
}
