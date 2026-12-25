# 配置参考

[文档索引](README.md) · [English](operator-guide.md#configuration)

安装脚本会生成安装目录下的 `.env`。手动部署可从 [`.env.example`](../.env.example) 复制一份；已有部署请修改现有文件，不要用示例覆盖。相对路径以服务工作目录为基准。

| 配置项 | 用途 |
| --- | --- |
| `PORT` | LabPanel 本地监听端口，默认 `8080`；与 FRP 的公网端口无关。 |
| `APP_LISTEN_ADDRESS` | 留空时监听所有地址；仅供本机反向代理访问时可填 `127.0.0.1`。 |
| `APP_TITLE` | 浏览器和面板顶部使用的标题。 |
| `JWT_SECRET` | 登录令牌签名密钥。生产环境必须使用独立的高强度随机值。 |
| `ADMIN_USERNAME`、`ADMIN_HASHED_PASSWORD` | 管理员用户名及 bcrypt 密码哈希。 |
| `APP_SERVICE`、`APP_SYSTEMD_SCOPE` | LabPanel systemd 服务名及作用域；安装脚本默认创建系统级 `lab-panel.service`。 |
| `FRP_SERVICE`、`TOML_PATH`、`FRPC_PATH` | FRP 服务名、客户端配置文件和可执行文件路径。 |
| `LXC_IMAGE`、`LXC_STORAGE_POOL`、`LXC_BACKUP_DIR` | LXD 默认镜像、默认存储池和备份目录。 |
| `LXC_GROUPS_PATH` | 容器分组持久化文件，默认 `./data/lxc_groups.json`。 |
| `METRICS_DB_PATH`、`METRICS_RETENTION_DAYS` | SQLite 文件与保留期，默认 `./data/metrics.db` 和 `30` 天；`0` 表示不自动清理。 |
| `DOCS_PATH`、`UPLOAD_PATH` | 面板文档（含 `index.json`）与上传文件的位置。独立部署可指向仓库外的数据目录。 |
| `GITHUB_PROXY`、`HTTP_PROXY`、`HTTPS_PROXY`、`ALL_PROXY`、`NO_PROXY` | 安装、更新所用的 GitHub 镜像或网络代理设置。 |

## 管理员密码

安装向导或系统设置可直接设置密码。若手动维护 `.env`，使用二进制生成 bcrypt 哈希：

```bash
./LabPanel hash-password 'replace-with-a-strong-password'
```

按 [示例文件](../.env.example) 的格式写入 `ADMIN_HASHED_PASSWORD`（双引号中转义 `$`）。升级旧版时，应用会尝试迁移 `.env` 中的 `ADMIN_PASSWORD`；请核对迁移结果，不要继续保留明文配置。

## 持久化数据

备份部署时，应覆盖 `.env`、SQLite 数据库、LXD 分组数据、容器备份、运维文档及上传目录。使用 FRP 时也备份现用的 `frpc.toml`。不要把这些文件和真实凭据提交进仓库。

## LXD 实验上报

1.3.2 起，容器使用固定入口 `http://kanban.lab-panel.lxd:27707`。运行中的 1.3.1 上报脚本需要将原地址改为新端口，或在实验结束后升级。升级保留历史数据和上报开关。新安装默认关闭，之前因 80 端口冲突而启用失败的主机，升级后需要在系统设置中开启一次。

1. 确认宿主机使用 LXD 管理的 `lxdbr0`，网桥 IPv4 的 TCP 27707 端口可用，LabPanel 可以访问本机 LXD 套接字和容器对应的宿主机 `/proc` 信息。
2. 启用时，若域名未解析，LabPanel 会在网桥 `raw.dnsmasq` 中追加 `interface-name=kanban.lab-panel.lxd,lxdbr0/4`，保留已有代理和其他配置。关闭时保留该 DNS 记录。若同名记录冲突，请用 `lxc network edit lxdbr0` 检查。容器应使用该网桥的 DNS。
3. 在“系统设置 → 实验上报”中允许本机 LXD 容器上报，点击“检查连通性”。在容器内执行 `curl --noproxy '*' -fsS http://kanban.lab-panel.lxd:27707/health` 确认应用实际可达。
4. 在“实验看板”中复制 Prompt 给容器内的 Agent，或直接阅读 [SKILL.md](../handlers/labpanel/SKILL.md)。多个作业可以重复使用同一段 Prompt。

注册时由宿主机核对来源地址、容器网络命名空间中的 TCP 连接及计算进程归属。上报和查询权限以 LXD 实例 UUID 为界，同一容器的用户共享新登记实验的读写权限。旧记录只在管理员面板中显示。关闭上报会停止网桥监听，已保存的数据仍可在面板查看。
