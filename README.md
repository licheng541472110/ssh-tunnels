# ssh-tunnels
一款go语言实现的ssh隧道的项目，应用于小程序开发测试，在公司访问家庭主机的远程桌面/nas系统等，将本地端口(8080,22,3389...)转发到互联网服务(80,2222,13389)，实现访问remote_ip:80 >> local:8080的效果。也可以将互联网服务器的端口映射到本地，local:3000 >> remote_ip:3000 实现私密访问，不需要暴露服务器3000 的端口。实现利用ssh自身的隧道，不需要任何第三方工具，服务器不需要安装任何软件，只需要一个密钥即可。



## 特性

基于 SSH 端口映射的客户端工具，支持断线自动重连和多端口映射。

- **两种运行模式**
  - `exec`：调用系统 openssh，最稳定、性能最好
  - `native`：纯 Go 实现（golang.org/x/crypto/ssh），不依赖外部 ssh 命令
- **两种隧道类型**
  - `remote`（反向转发）：把本地端口映射到远程服务器，用于内网穿透
  - `local`（本地转发）：把远程服务器端口映射到本地，用于访问远程服务
- **断线重连**：任意一端断开，自动按配置间隔重连，线性退避（最大 120s）
- **多端口映射**：一个进程可同时维护多条隧道
- **密钥/密码认证**：支持私钥和明文密码两种方式

## 快速开始

### 1. 服务端准备（只需一次）

在公网服务器上确保：
- SSH 服务已开放（默认 22）
- `/etc/ssh/sshd_config` 开启反向转发：
  ```ini
  GatewayPorts yes
  AllowTcpForwarding yes
  ```
- 重启 sshd：`systemctl restart sshd`

### 2. 配置客户端

复制 `config.yaml` 并修改：

```yaml
mode: native
retry_interval: 5

ssh:
  server: "你的服务器IP"
  port: 22
  user: "root"
  private_key: "C:/Users/xxx/.ssh/id_rsa"

tunnels:
  # 远程（反向）转发：把本地的 80 端口暴露到远程服务器的 20080 端口
  - type: remote
    remote_host: "0.0.0.0"
    remote_port: 20080
    local_host: "127.0.0.1"
    local_port: 80

  # 本地转发：把远程服务器的 3306 端口映射到本地的 33060 端口
  - type: local
    local_host: "127.0.0.1"
    local_port: 33060
    remote_port: 3306
```

### 3. 运行

**Windows：**
```powershell
./ssh-tunnels.exe -config=config.yaml
```

**Linux：**
```bash
chmod +x nps-ssh-linux
./ssh-tunnels-linux -config=config.yaml
```


## 隧道类型详解

### type=remote（反向转发）

将本地的服务暴露到远程服务器上，适合**内网穿透**场景。

```
远程客户端
     │
     ▼
远程服务器（公网）
  监听 remote_host:remote_port
     │  SSH 反向隧道
     ▼
本机（内网）
  连接 local_host:local_port
     │
     ▼
本地服务
```

| 字段 | 说明 | 默认值 |
|------|------|--------|
| `type` | 固定 `remote` | `remote` |
| `remote_host` | 远程服务器绑定地址 | `0.0.0.0` |
| `remote_port` | 远程服务器暴露端口 | 必填 |
| `local_host` | 本地目标地址 | `127.0.0.1` |
| `local_port` | 本地目标端口 | 必填 |

`remote_host` 说明：
- `0.0.0.0`（默认）：所有机器均可通过服务器 IP 访问映射端口
- `127.0.0.1`：仅服务器本机可以访问

示例：把内网 Windows 的 RDP 暴露到公网
```yaml
- type: remote
  remote_port: 13389
  local_host: "192.168.1.100"
  local_port: 3389
```

### type=local（本地转发）

将远程服务器上的端口映射到本地，适合**访问远程服务**场景。

```
本机
  监听 local_host:local_port
     │  SSH 本地隧道
     ▼
远程服务器（SSH 目标）
  连接 127.0.0.1:remote_port
     │
     ▼
远程服务器上的服务（或通过远程可访问的服务）
```

| 字段 | 说明 | 默认值 |
|------|------|--------|
| `type` | 固定 `local` | 非默认，需显式设置 |
| `local_host` | 本地监听地址 | `127.0.0.1` |
| `local_port` | 本地监听端口 | 必填 |
| `remote_port` | 远程服务器上的目标端口 | 必填 |
| `remote_host` | **无效，固定 `127.0.0.1`** | 被忽略 |

`local_host` 说明：
- `127.0.0.1`（默认）：仅本机可访问映射端口
- `0.0.0.0`：局域网其他机器也可访问

示例：通过跳板机访问远程服务器的 MySQL
```yaml
- type: local
  local_host: "127.0.0.1"
  local_port: 33060
  remote_port: 3306
```
此时连接本机 `127.0.0.1:33060` 即相当于连接远程服务器的 `127.0.0.1:3306`。

## 模式对比

| 特性 | exec 模式 | native 模式 |
|------|----------|------------|
| 依赖 | 需要系统安装 `ssh` | 零依赖，单文件 |
| 性能 | 最好（直接调用 openssh） | 很好 |
| 密码认证 | 需额外工具（sshpass/plink） | 原生支持 |
| 适用场景 | Linux/Mac/已装 openssh 的 Windows | Windows 便携、独立部署 |

## 配置文件完整参考

```yaml
mode: native                # exec 或 native
retry_interval: 5           # 断线重连间隔（秒）

ssh:
  server: "1.2.3.4"         # 服务器地址
  port: 22                  # SSH 端口
  user: "root"              # 用户名
  private_key: "/path/key"  # 私钥路径（推荐）
  password: "xxx"           # 密码（native 模式可用）

tunnels:
  # 远程转发：内网穿透
  - type: remote            # 可选，默认 remote
    remote_host: "0.0.0.0"  # 远程绑定地址（可选，默认 0.0.0.0）
    remote_port: 20080      # 远程暴露端口
    local_host: "127.0.0.1" # 本地目标地址（可选，默认 127.0.0.1）
    local_port: 80          # 本地目标端口

  # 本地转发：访问远程服务
  - type: local             # 必须显式设为 local
    local_host: "127.0.0.1" # 本地监听地址（可选，默认 127.0.0.1）
    local_port: 2222        # 本地监听端口
    remote_port: 22         # 远程目标端口（remote_host 固定 127.0.0.1）
```

## 服务端加速断开

客户端异常断线（如断电）时，服务端可能长时间保留端口绑定。建议在服务端配置：

```ini
# /etc/ssh/sshd_config
ClientAliveInterval 30
ClientAliveCountMax 2
```

然后重启 sshd：
```bash
systemctl restart sshd
```

## 编译

```bash
# Windows
go build -o ssh-tunnels.exe

# Linux
GOOS=linux GOARCH=amd64 go build -o ssh-tunnels-linux
```

