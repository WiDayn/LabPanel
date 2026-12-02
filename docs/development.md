# 开发指南

[文档索引](README.md) · [English](operator-guide.md#development)

## 本地运行

准备 Go（`go.mod` 声明 `1.21`）和与当前 pnpm 兼容的 Node.js。克隆项目后，在仓库根目录启动 API：

```bash
cp .env.example .env
go run .
```

另开终端启动前端：

```bash
cd frontend
pnpm install --frozen-lockfile
pnpm dev
```

打开 Vite 输出的本地地址。开发服务器默认把 `/api` 代理到 `http://localhost:8080`；如果修改后端端口，也要调整 [Vite 配置](../frontend/vite.config.js)。不要把带默认凭据的开发实例公开。

## 构建与测试

在仓库根目录执行：

```bash
go test ./...
./build.sh
```

构建生成 Linux 二进制 `LabPanel` 和前端资源 `frontend/dist/`。版本来自 [前端包配置](../frontend/package.json)，构建时一并写入提交 ID 和日期。线上升级请使用 [更新流程](installation.md#更新)，不要直接覆盖正在运行的二进制。

## 代码导航

| 路径 | 职责 |
| --- | --- |
| [`config/`](../config/) | 环境变量、`.env` 加载及配置迁移 |
| [`handlers/`](../handlers/) 与 [`middleware/`](../middleware/) | HTTP API 和鉴权 |
| [`service/`](../service/) 与 [`models/`](../models/) | 运维逻辑和数据模型 |
| [`frontend/`](../frontend/) | Vue 界面和 Apache ECharts 图表 |

## 常见构建问题

- **pnpm 提示 Node.js 版本过低**：用和目标 pnpm 兼容的 Node.js。若部署主机通过 nvm 管理 Node.js，建议用部署目录所有者运行更新脚本，不要手动加 `sudo`。
- **`packages field missing or empty`**：检查 [工作区定义](../frontend/pnpm-workspace.yaml) 是否完整，以及是否在 `frontend/` 中执行。
- **无法写入 `frontend/dist`**：确认目录所有权和运行构建的用户；以前若以 root 构建，不要为了解决权限问题而把目录改成全员可写。
