# LXD 容器

[文档索引](README.md) · [English](operator-guide.md#lxd)

## 环境检查

先安装、初始化 LXD，并用 **运行 LabPanel 的账号** 验证能访问本机 LXD：

```bash
lxc version
lxc list
```

若 LXD 尚未初始化，在新主机上按部署要求运行 `lxd init`，配置网络和存储池。非 root 服务账号需要相应的 LXD 权限；只给受信任的服务账号或管理员授予 `lxd` 组权限。

## 存储池与目录挂载

- 创建或恢复容器时，优先使用表单选择的池；未选择时读取 `LXC_STORAGE_POOL`，两者都为空则由 LXD 的配置决定。
- 根盘没有显式大小时，LabPanel 在受支持的池上尝试设置默认 `200 GB`。`dir` 池需要在 ext4 或 XFS 文件系统上启用项目配额；未检测到支持时，面板会提示限额未应用，不会自动换池或格式化磁盘。
- 在「容器配置 → 目录挂载」中添加或编辑目录。可复用同一宿主机上其他 LXD 容器的挂载作为模板；选中后仍可调整路径和「只读 / 读写」模式。设备名在目标容器内必须唯一，也不能与继承设备重名。
- 新增或修改目录挂载时，源目录应位于 `/mnt`、`/media` 或 `/srv` 下已挂载的受支持本地文件系统内，并且不能通过符号链接指定。根盘和存储池卷不作为目录挂载编辑。

## NVIDIA GPU

宿主机需能运行 `nvidia-smi`。新建和恢复默认尝试让容器访问宿主机的全部 NVIDIA GPU，而非只分配 GPU 0。兼容版本使用 `nvidia.runtime`；支持 CDI 且已移除旧选项的版本使用 `nvidia.com/gpu=all`。

```bash
lxc exec my-container -- nvidia-smi -L
```

如果新版 LXD 在导入时拒绝旧备份中已移除的配置，应在兼容的 LXD 上清理旧 NVIDIA 设置后重新导出。LabPanel 不会改写原始备份。

## 创建、恢复与 SSH

镜像需包含 OpenSSH 服务端。LabPanel 等待 cloud-init（如有）完成后配置 SSH，并检查最终生效结果。创建或导入已完成、但后续配置失败时，面板会保留实例并提示失败阶段；先检查该容器，不要重复提交同名创建。

需要通过公网连接时，参阅 [FRP 与公网访问](frp-public-access.md)。
