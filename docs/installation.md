# 安装与更新

[文档索引](README.md) · [English](operator-guide.md#installation-and-updates)

## 安装

在运行 systemd 的 Linux 主机上执行。安装脚本拉取代码、构建前后端并配置 `lab-panel.service`，默认目录为 `/opt/LabPanel`。LXD、Docker 和 NVIDIA 驱动需另外准备。

```bash
curl -fsSL https://raw.githubusercontent.com/WiDayn/LabPanel/main/install.sh -o install.sh
sudo bash install.sh
```

设置独立的管理员密码，不要在可被外部访问的主机上保留默认的 `admin` 密码。脚本末尾会打印安装信息和登录凭据，不要把完整输出贴到公开日志。

非交互安装示例（先替换密码；用 `/dev/null` 关闭安装向导）：

```bash
sudo env INSTALL_DIR=/opt/LabPanel PORT=8080 \
  ADMIN_USERNAME=admin ADMIN_PASSWORD='replace-with-a-strong-password' \
  USE_FRP=n bash install.sh </dev/null
```

如果已有 FRP 客户端，建议在向导中选择「使用已有 frpc」，或用 `USE_FRP=y FRP_MODE=custom` 配合 `FRPC_PATH`、`FRP_CONFIG_PATH` 和 `FRP_SERVICE`。若选择 `FRP_MODE=install`，请填写 `FRP_SERVER_ADDR`、`FRP_SERVER_PORT` 和 `FRP_AUTH_TOKEN`。详见 [FRP 与公网访问](frp-public-access.md)。

## 更新

可在「系统设置 → 系统更新」检查版本并选择更新线路，也可以在安装目录执行：

```bash
cd /opt/LabPanel
./update.sh
```

建议用部署目录的所有者运行更新脚本，需要控制 systemd 时脚本会调用 `sudo`。脚本要求工作区中的受跟踪文件无本地改动。当前提交是目标提交的祖先时，允许跳过中间版本直接更新。

脚本先在独立工作区构建目标版本，再停止 LabPanel、替换构建产物并检查新版本。切换失败时会尝试恢复旧产物和服务。需要保留的站点补丁可用 `git diff --binary` 生成，存放在 Git 公共目录中的 `labpanel-local.patch`；补丁冲突时构建会停止。

从仍有独立端口转发功能的版本升级时，先阅读 [FRP 迁移说明](frp-public-access.md#旧版迁移)。

## GitHub 访问

脚本支持比较 GitHub 直连和镜像线路。`GITHUB_PROXY=off` 禁用 GitHub 镜像前缀；`GITHUB_PROXY=https://gh-proxy.com/` 指定候选镜像。`HTTPS_PROXY` 等标准代理变量则控制出站连接。**下载 `install.sh` 本身发生在脚本启动之前**，需要代理时先给下载命令配置线路，并核对来源。

## 排查服务

```bash
systemctl status lab-panel --no-pager
journalctl -u lab-panel -n 100 --no-pager
curl -fsS http://127.0.0.1:8080/api/version
```

如已修改端口或服务名，替换上述示例值。更新脚本在本机回环地址上检查版本，请确保对应端口可以从 `127.0.0.1` 访问。
