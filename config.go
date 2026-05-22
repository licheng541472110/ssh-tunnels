package main

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Mode          string    `yaml:"mode"`           // exec 或 native
	RetryInterval int       `yaml:"retry_interval"` // 断线重连间隔（秒）
	Tunnels       []Tunnel  `yaml:"tunnels"`
	SSH           SSHConfig `yaml:"ssh"`
}

type SSHConfig struct {
	Server     string `yaml:"server"`
	Port       int    `yaml:"port"`
	User       string `yaml:"user"`
	Password   string `yaml:"password"`
	PrivateKey string `yaml:"private_key"`
}

type Tunnel struct {
	Type       string `yaml:"type"`
	RemoteHost string `yaml:"remote_host"`
	RemotePort int    `yaml:"remote_port"`
	LocalHost  string `yaml:"local_host"`
	LocalPort  int    `yaml:"local_port"`
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %w", err)
	}

	// 默认值
	if cfg.Mode == "" {
		cfg.Mode = "exec"
	}
	if cfg.RetryInterval <= 0 {
		cfg.RetryInterval = 5
	}
	if cfg.SSH.Port <= 0 {
		cfg.SSH.Port = 22
	}

	// 校验
	if cfg.SSH.Server == "" || cfg.SSH.User == "" {
		return nil, fmt.Errorf("ssh.server 和 ssh.user 不能为空")
	}
	if cfg.SSH.Password == "" && cfg.SSH.PrivateKey == "" {
		return nil, fmt.Errorf("ssh.password 和 ssh.private_key 至少填一个")
	}
	if len(cfg.Tunnels) == 0 {
		return nil, fmt.Errorf("tunnels 不能为空")
	}
	for i, t := range cfg.Tunnels {
		if t.Type == "" {
			cfg.Tunnels[i].Type = "remote"
		}
		if t.Type != "local" && t.Type != "remote" {
			return nil, fmt.Errorf("tunnel type 必须是 local 或 remote")
		}

		if cfg.Tunnels[i].Type == "local" {
			// type=local: remote_host 无意义，固定转发远程服务器自身的端口
			cfg.Tunnels[i].RemoteHost = "127.0.0.1"
			// local_host 只能是 127.0.0.1 或 0.0.0.0
			if t.LocalHost != "127.0.0.1" && t.LocalHost != "0.0.0.0" {
				cfg.Tunnels[i].LocalHost = "127.0.0.1"
			}
		} else {
			// type=remote: remote_host 为空时默认 0.0.0.0
			if t.RemoteHost == "" {
				cfg.Tunnels[i].RemoteHost = "0.0.0.0"
			}
			if t.LocalHost == "" {
				cfg.Tunnels[i].LocalHost = "127.0.0.1"
			}
		}

		if t.RemotePort <= 0 || t.LocalPort <= 0 {
			return nil, fmt.Errorf("tunnel 的端口必须大于 0")
		}
	}

	return &cfg, nil
}
