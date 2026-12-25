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

从 1.3.3 起，容器直接访问 `http://kanban.lab-panel.lxd` 获取 Skill，`/SKILL.md` 也提供同一份内容。升级前请让旧版作业完成最后一次上报，或将脚本中的 `:27707` 去掉。新安装默认关闭上报，升级保留开关和历史记录。

1. 使用 LXD 管理的 `lxdbr0` 和私有 IPv4 子网。LabPanel 需要访问本机 LXD 套接字和宿主机 `/proc`，并有权通过 `ip` 命令管理网桥地址及监听 TCP 80。绑定在网关主 IP 的其他服务可继续使用 80 端口，绑定所有地址的服务会造成冲突。
2. 启用时从 LXD DHCP 池中预留一个空闲 IP，记录到网桥的 `user.labpanel.kanban`。服务将该地址作为独立的 `/32` 地址添加到网桥，并在 `raw.dnsmasq` 中将旧的看板规则迁移为 `host-record`。已有的其他 DNS 记录保留。关闭时停止监听，保留地址和预留配置。重启或网桥重建后，服务自动恢复地址。请勿将预留地址手工分配给容器。
3. 在“系统设置 → 实验上报”里检查连通性。容器应使用网桥 DNS，可以用 `curl --noproxy '*' -fsS http://kanban.lab-panel.lxd/health` 检查。若同名规则冲突，请先检查 `lxc network show lxdbr0`。
4. 在“实验看板”中复制 Prompt 给容器内的 Agent，或直接阅读 [SKILL.md](../handlers/labpanel/SKILL.md)。多个作业可以重复使用同一段 Prompt。

注册时由宿主机核对来源地址、容器网络命名空间中的 TCP 连接及计算进程归属。上报和查询权限以 LXD 实例 UUID 为界，同一容器的用户共享新登记实验的读写权限。旧记录只在管理员面板中显示。关闭上报会停止网桥监听，已保存的数据仍可在面板查看。
