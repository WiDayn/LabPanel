---
name: labpanel
description: 在 LXD 容器中把实验注册到 LabPanel，看板跟踪阶段、进度和结果。适用于新任务、已有任务和批量实验。
---

# LabPanel 实验上报

在实验所在容器内直连 http://kanban.lab-panel.lxd:27707 ，禁用代理和重定向。无需登录或令牌。可先用 `curl --noproxy '*' -fsS http://kanban.lab-panel.lxd:27707/health` 检查连通性。写请求使用 POST 和 `Content-Type: application/json`，每次最多 16 KiB。

自己选择训练回调、读取已有日志或按子任务计数。保持已有作业运行。确保上报随任务持续运行，网络错误不得中断计算。只上报当前实验的元数据，避免提交密钥、原始日志和含凭据的命令行。

## 注册

向 `/api/v1/register` 发送实际值。作业名为“项目-任务-变体”，每段仅用小写英文字母和数字。localPid 填实际计算进程的容器内 PID，日志跟踪也要填被跟踪进程。一个实验绑定一个主进程，多卡作业选择实际持有 GPU 的代表进程。cwd 必填，路径使用容器内绝对路径，未知的 output、log 留空。备注最多 200 字。

```json
{"name":"geoair-train-baseline","localPid":123,"cwd":"/workspace/GeoAir","output":"/workspace/GeoAir/results","log":"/workspace/GeoAir/run.log","note":"基线，种子 42","source":"训练回调","stages":["准备数据","训练","验证"],"seq":1,"step":1,"value":0,"total":1,"unit":"批","state":"运行中"}
```

保存响应中的整数 id。重试同一运行中的注册使用相同名称、目录和进程。只有首次注册发送元数据，后续携带返回的 id。

## 更新和结束

按真实流程列出最多 50 个阶段。step 从 1 开始，Step 2/3 代表第 2 个阶段。value、total 为阶段内非负整数，总量未知填 0。切换阶段时立即更新，每 5–30 秒上报快照或心跳，超过 90 秒显示上报中断。seq 逐次递增，重试同一快照保留 seq，阶段和同阶段计数不能倒退。

`/api/v1/progress` 示例

```json
{"id":42,"seq":2,"step":2,"value":36,"total":80,"unit":"epoch","state":"运行中"}
```

在进程退出前向 `/api/v1/finish` 发送最后快照。state 按真实结果填“已完成”“失败”或“已取消”。只有确认成功后才标记已完成。

```json
{"id":42,"seq":3,"step":3,"value":1,"total":1,"unit":"批","state":"已完成"}
```

GET `/api/v1/status?id=42` 返回本容器相应记录的数组，省略 id 查询本容器全部记录。用返回值核对阶段、进度和结束状态，向用户反馈实验 ID 和结果路径。400 检查字段与进程是否存活，403 检查是否从同一容器直连，409 先查询最新 seq 和状态。仅对临时网络错误和 5xx 做有限退避重试。
