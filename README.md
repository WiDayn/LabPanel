# LabPanel v2 Preview

当前分支为 `preview`，提供整机、GPU 与容器监控，实验看板，LXC 与 Docker 管理，存储与备份，FRP 端口转发，Markdown 文档和系统设置。

与正式版并行部署时，在独立目录检出 `preview`，使用 Node.js 22.12+、pnpm 和 Go 1.22+ 运行 `./build.sh`。向进程传入 `PORT=18081`、`LABPANEL_UPSTREAM=http://127.0.0.1:8080` 和 `APP_SERVICE=lab-panel-preview`，将工作目录指向该检出目录。使用 systemd 用户服务时另设 `APP_SYSTEMD_SCOPE=user`。让 `update.sh` 通过独立的 `.env` 读取相同配置。

并行实例的管理服务监听回环地址，沿用正式版登录、数据和上报网关。所有管理操作会写入同一台主机，在线更新只针对当前预览服务。实验仍通过 `http://kanban.lab-panel.lxd` 注册和上报。并行模式下，容器通过该域名和 Preview 的 `PORT` 读取只读的 `/instructions.json`，独立模式直接使用网关的 80 端口。看板的「复制 Prompt」会自动选择同步地址。

与 1.3.x 并行部署时，可在 Preview 的 `.env` 中将 `LABPANEL_STAGE_SOURCE` 设为正式版监控数据库的绝对路径。Preview 每两秒只读采集阶段起点，将时间记录保存在自己的 `data/experiment-stages.json` 中。缺少中间切换记录的阶段显示合计耗时。独立部署时由上报服务直接记录阶段切换。

下文快速开始适用于正式版。

**面向实验室 GPU 服务器和自托管 Linux 主机的轻量管理面板。**

[English](README.en.md) · [快速开始](#快速开始) · [文档索引](docs/README.md)

谁的容器在占用 GPU？服务器刚重启，容器的 SSH 映射还能用吗？LabPanel 把主机指标、容器和 FRP 放在同一个 Web 界面里：看清资源归属，处理常见运维操作，再回到手头的工作。

## 核心功能

| 要做什么 | LabPanel 能做什么 |
| --- | --- |
| 找到资源占用者 | 追踪 CPU、内存、网络和 NVIDIA GPU 指标；在进程表中查看容器归属，定位资源使用来源。监控历史保存在本机 SQLite。 |
| 管理容器 | 创建、分组、备份与恢复 LXD 容器；管理存储池与目录挂载。也可在已配置 Docker 的主机上管理容器和本地镜像。 |
| 管理公网入口 | 管理 `frpc` 服务及 TCP/UDP 规则。支持将规则绑定到符合条件的 LXD 容器，也可保留手动目标。 |
| 维护面板 | 在系统设置中检查更新，在面板内维护 Markdown 运维笔记。 |

## 快速开始

在运行 systemd 的 Linux 主机上下载安装脚本。检查脚本内容后运行：

```bash
curl -fsSL https://raw.githubusercontent.com/WiDayn/LabPanel/main/install.sh -o install.sh
sudo bash install.sh
```

在向导中设置管理员密码和访问端口。安装后打开终端打印的地址（默认端口 `8080`）。FRP 可以跳过；LXD、Docker 和 NVIDIA GPU 功能需要在宿主机上分别准备对应环境。

| 想了解 | 指南 |
| --- | --- |
| 无人值守安装、代理、升级与回滚 | [安装与更新](docs/installation.md) |
| 账号、监听地址、数据路径、监控保留期 | [配置参考](docs/configuration.md) |
| LXD、GPU、存储配额及目录挂载 | [LXD 操作指南](docs/lxd.md) |
| 复用 `frpc`、绑定容器、映射 SSH | [FRP 与公网访问](docs/frp-public-access.md) |
| 本地开发、构建和排错 | [开发指南](docs/development.md) |

后端使用 Go，前端使用 Vue 3 和 Apache ECharts。完整文档见 [docs/](docs/README.md)。

## TODO

- [ ] 为版本更新提供进度条。
- [ ] 建立插件系统，支持自定义 IPMI 接入等扩展。
- [x] 支持 LXD 容器注册实验、上报阶段进度并关联 GPU 和进程监控。
- [ ] 硬盘占用与存储池管理。
