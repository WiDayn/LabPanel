---
name: labpanel
description: 在 LXD 容器中把实验注册到 LabPanel，看板跟踪阶段、进度和结果。适用于新任务、已有任务和批量实验。
---

# LabPanel 实验上报

在实验所在容器内直连 http://kanban.lab-panel.lxd ，禁用代理和重定向。无需登录或令牌。可先用 `curl --noproxy '*' -fsS http://kanban.lab-panel.lxd/health` 检查连通性。写请求使用 POST 和 `Content-Type: application/json`，每次最多 16 KiB。

自己选择训练回调、读取已有日志或按子任务计数。保持已有作业运行。确保上报随任务持续运行，网络错误不得中断计算。只上报当前实验的元数据，避免提交密钥、原始日志和含凭据的命令行。

## 注册

向 `/api/v1/register` 发送实际值。作业名为“项目-任务-变体”，每段仅用小写英文字母和数字。localPid 填实际计算进程的容器内 PID，日志跟踪也要填被跟踪进程。单进程使用多张卡时，母机自动汇总该进程的所有显卡。cwd 必填，路径使用容器内绝对路径，未知的 output、log 留空。备注最多 200 字。

```json
{"name":"geoair-train-baseline","localPid":123,"cwd":"/workspace/GeoAir","output":"/workspace/GeoAir/results","log":"/workspace/GeoAir/run.log","note":"基线，种子 42","source":"训练回调","stages":["准备数据","训练","验证"],"seq":1,"step":1,"value":0,"total":1,"unit":"批","etaSeconds":3600,"state":"运行中"}
```

多进程训练（如 torchrun、DDP）只注册一个实验。localPid 选贯穿实验的主进程，另用 localPids 填写本机本容器中属于这次实验的全部计算进程 PID，例如 `"localPid":123,"localPids":[124,125]`。核对进程树和作业归属，避免将同名的其他作业纳入。由一个进程汇报统一进度。worker 启动较晚或重启时，在下一次 progress 携带完整的新 localPids 列表，省略时沿用上次绑定，空数组仅保留主进程。

保存响应中的整数 id。重试同一运行中的注册使用相同名称、目录和进程。后续携带返回的 id。

## 更新和结束

按真实流程列出最多 50 个阶段。step 从 1 开始，Step 2/3 代表第 2 个阶段。value、total 为阶段内非负整数，总量未知填 0。切换阶段时立即更新，每 5–30 秒上报快照或心跳，超过 90 秒显示上报中断。seq 逐次递增，重试同一快照保留 seq，阶段和同阶段计数不能倒退。

注册、切换阶段和每次 progress 都重新计算 `etaSeconds`，用正整数秒表示整个实验的剩余时间，包括后续阶段。优先用训练框架、调度器或同配置实测耗时。心跳要扣除已经过去的时间，重试同一 seq 必须保持整个请求体一致。若只有阶段 ETA，或无法推算全程，请省略此字段，如实传递阶段计数。看板会用有效进度的指数平滑速率、同类实验历史或阶段耗时粗估，并标明来源。结束时省略 ETA。

`/api/v1/progress` 示例

```json
{"id":42,"seq":2,"step":2,"value":36,"total":80,"unit":"epoch","etaSeconds":1800,"state":"运行中"}
```

在进程退出前向 `/api/v1/finish` 发送最后快照。state 按真实结果填“已完成”“失败”或“已取消”。只有确认成功后才标记已完成。

```json
{"id":42,"seq":3,"step":3,"value":1,"total":1,"unit":"批","state":"已完成"}
```

GET `/api/v1/status?id=42` 返回本容器相应记录的数组，省略 id 查询本容器全部记录。用返回值核对阶段、进度和结束状态，向用户反馈实验 ID 和结果路径。400 检查字段与进程是否存活，403 检查是否从同一容器直连，409 先查询最新 seq 和状态。仅对临时网络错误和 5xx 做有限退避重试。

## 同步 Prompt 和 Skill

启动、恢复和长任务每 5 分钟在上报线程之外检查一次 `{{guides}}/instructions.json`。仅同步与 LabPanel 上报相关的文本。每次校验本地内容，遇到损坏、缺失或改动要重新取回。304 沿用已校验缓存，200 校验通过后原子替换。读取新内容时保留现有实验、seq、计数和用户配置。临时故障使用有效缓存并重试，首次离线时等待恢复，计算继续。以下 Python 3 示例可放在独立上报进程中，由单个写入者调用。

```python
import hashlib, json, os, tempfile
from http.client import HTTPException
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.request import HTTPRedirectHandler, ProxyHandler, Request, build_opener

class DirectOnly(HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None

def checked(raw):
    doc = json.loads(raw)
    prompt, skill = doc["prompt"], doc["skill"]
    if not all(isinstance(s, str) and s.strip() for s in (prompt, skill)):
        raise ValueError("empty instructions")
    digest = hashlib.sha256((prompt + "\0" + skill).encode()).hexdigest()
    if digest != doc["revision"]:
        raise ValueError("incomplete instructions")
    return doc

def sync_labpanel():
    url = "{{guides}}/instructions.json"
    cache = Path(os.environ.get("XDG_CACHE_HOME") or Path.home()/".cache") / "labpanel"
    path = cache / (hashlib.sha256(url.encode()).hexdigest() + ".json")
    errors = (OSError, URLError, HTTPException, ValueError, KeyError, TypeError)
    try:
        old = checked(path.read_bytes())
    except errors:
        old = None
    headers = {"If-None-Match": '"' + old["revision"] + '"'} if old else {}
    client = build_opener(ProxyHandler({}), DirectOnly())
    try:
        with client.open(Request(url, headers=headers), timeout=4) as response:
            if response.status != 200:
                return old
            raw = response.read(131073)
            if len(raw) > 131072:
                return old
            new = checked(raw)
        if old == new:
            return old
        cache.mkdir(mode=0o700, parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(dir=cache) as tmp:
            staged = Path(tmp) / "instructions.json"
            staged.write_bytes(raw)
            staged.replace(path)
        return new
    except HTTPError as error:
        error.close()  # urllib also reports 304 here
        return old
    except errors:
        return old
```
