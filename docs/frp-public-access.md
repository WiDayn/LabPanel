# FRP 与公网访问

[文档索引](README.md) · [English](operator-guide.md#frp)

FRP 由公网服务器上的 `frps` 和内网宿主机上的 `frpc` 组成。访问者连接公网地址和端口，`frps` 将流量交给 `frpc`，再由 `frpc` 转发给容器或其他内网服务。使用 FRP 不会自动限制谁能访问暴露的端口。

## 接入现有 FRP 客户端

在 LabPanel 的 `.env` 中检查 `FRPC_PATH`、`TOML_PATH` 和 `FRP_SERVICE`。在客户端的 `frpc.toml` 中启用本地 `webServer`，供面板请求热重载；不要将该管理端口暴露到公网。

```toml
serverAddr = "frps.example.com"
serverPort = 7000

[auth]
token = "replace-with-your-token"

[webServer]
addr = "127.0.0.1"
port = 7400
```

`serverPort` 是 `frps` 接收客户端连接的端口；`webServer.port` 是本地管理端口。二者都不是代理规则的公网映射端口，也不等同于 LabPanel 的 `PORT`。

## 映射容器 SSH

1. 在 LXC 页面创建容器，确认宿主机能访问该容器的 SSH 服务。
2. 在 FRP 管理中新增 TCP 代理，如 `ssh-my-container`。本地端口填 `22`，公网端口填一个允许并且未占用的端口，例如 `22222`。
3. 目标优先选择「绑定容器」。绑定适用于本机默认 LXD 项目中使用受管网桥 IPv4 DHCP 的容器，保存时面板会核验租约并保留地址。不符合条件时，可选择「手动目标」并填写 `frpc` 能访问的内网地址。
4. 保存后核对规则和服务状态，再从外部连接。公网地址是 `frps` 所在主机：

   ```bash
   ssh -p 22222 root@frps.example.com
   ```

尽量通过防火墙或私有网限制来源，并优先使用密钥认证。不要直接向公网开放使用弱密码或共享密码的 SSH 服务。

## 旧版迁移

现有 FRP 规则会保留原目标。「待确认」表示需要人工核对，并不代表面板已自动重新绑定。解除绑定后，已保留地址仍由 LXD 管理。

升级前如果仍启用了旧版的独立转发规则（`PORT_FORWARDS_PATH`，默认 `./data/port_forwards.json`），升级检查会阻止切换。先验证替代的 FRP 入口，再在旧版中停用独立规则；原文件保留供查阅和回滚。

## 排查

```bash
/usr/local/bin/frpc verify -c /etc/frp/frpc.toml
systemctl status frpc --no-pager
```

若使用了自定义路径或服务名，替换上述示例。连接失败时，按顺序检查公网端口是否开放、`frpc` 是否已连到 `frps`，以及宿主机是否能到达容器地址与端口。
