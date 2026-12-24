# Quota CLI Server（Windows 托盘服务器）

`cli-server/` 是一个独立的 Go 模块，产出单个自包含的 Windows 可执行文件 `quota-cli-server.exe`。
它常驻系统托盘，在局域网内提供很小的 HTTP 接口，让设备（额度屏）在需要开始一个 **7d** 额度窗口时，
调用本机已登录的 Codex CLI 或 Antigravity 的 agy CLI 发一次最小请求。服务器本身不轮询、不定时触发，
只响应设备发来的 `/warmup`。

本轮**不实现 Claude**：设备侧跳过 `claude:7d`，服务器收到 `claude` 也会返回失败，不会执行任何命令。

> 当前验证状态：Linux 上的 Go 单元测试、`go vet`、`-race` 和 Windows 交叉编译已经通过；
> 托盘、自安装、开机启动、剪贴板、防火墙、真实 Codex/agy 调用需要 Windows 实机验证，见文末清单。
> 本仓库的开发环境是 Linux，**没有运行过真实 Codex/agy 或真实模型请求**，测试全部使用假 CLI 脚本。

## 与设备的约定

- 设备配置使用 `--cli-server http://<host>[:<port>]`，**只接受 `http://host[:port]`，不要带路径或查询参数**；
  省略端口时设备默认连接 8787（与本服务器默认端口一致），也可以显式写 `:80` 等其他端口。主机名只含 ASCII 字母、数字、`.`、`-`、`_`；CLI 按标准 URL 规范化（IDN→punycode、`%` 转义、`127.1`→`127.0.0.1`），设备串口直接配置只接受规范化后的主机字符集，数字主机只接受标准四段十进制 IPv4（`127.1`/`0x7f000001`/前导零/末尾点拒绝），推荐用 CLI。末尾的 `/` 会被 CLI 规范化掉，设备解析时也会忽略。设备会在后面拼上 `/warmup`。
- 只有设备对 `rows` 中已配置且正在监视的 **7d** 窗口触发；5h 不触发。服务器不关心 5h，收到 `"window":"5h"` 会拒绝。
- 设备对每个目标同步等待结果，最多约 210 秒；服务器命令超时默认 180 秒，HTTP 超时留到
  180+30=210 秒。两边默认值是对齐的。如果设备同时有多个目标需要初始化，它会依次发请求，
  等待时间累计（主循环也会被占用）。另见下面 `command_timeout_seconds` 的说明。
- 目标映射：

  | 设备 target | 设备窗口 | 服务器动作 |
  | --- | --- | --- |
  | `chatgpt` | `chatgpt:7d` | Codex CLI |
  | `antigravity-gemini` | `antigravity:7d` | agy CLI，Gemini 池 |
  | `antigravity-3p` | `antigravity:3p-7d` | agy CLI，Claude/GPT 池 |
  | `claude` | `claude:7d` | 本轮不支持，返回 ok:false |

- 无 token、无鉴权（用户明确选择）。服务器只接受私有/回环/链路本地/CGNAT 来源地址，见“来源限制”。

## 安装、开机启动与卸载

### 首次运行（自安装）

双击下载的单个 exe。没有安装向导、控制台或主窗口。

1. 如果当前 exe 路径不是安装路径，程序先检查单实例互斥量。
2. 没有已安装实例运行时：把自身复制到
   `%LOCALAPPDATA%\Programs\QuotaCliServer\quota-cli-server.exe`。
   先写同目录临时文件，再用原子替换改名，避免中断后留下半个 exe。
3. 写入当前用户的启动项：
   `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`，值名 `QuotaCliServer`，
   值为带引号的已安装 exe 绝对路径。不需要管理员权限。
4. 释放单实例锁，启动已安装副本，原下载进程退出。原下载文件之后可以删除。

如果已经有一个已安装实例在运行（它持有单实例锁），再运行下载的新 exe 时不会覆盖正在运行的 exe，
只会尝试启动已安装副本（后者发现已有实例后会静默退出）。**升级方式：先从托盘菜单“退出”，再运行新的 exe。**
安装完成后，从托盘退出再手动运行已安装副本，会重新确认启动项是否存在。

### 单实例

使用命名互斥量 `Local\QuotaCliServer.SingleInstance`（每个登录会话一个），避免同一会话出现两个托盘。
目前不做跨会话锁：如果两个 Windows 用户同时登录并各自启动一份，两份都会尝试监听同一个端口，
后启动的那份会监听失败，但仍显示托盘，并在工具提示和日志中提示监听失败。见“已知未验证项”。

### 开机启动

- 启动项是 HKCU 当前用户 Run 值，用户登录后自动启动，不需要管理员。
- 从托盘“退出”只结束当前进程，不会删除 Run 值；下次登录仍会启动。
- 服务器启动时（无论是首次安装后的自启动，还是之后每次运行）都会刷新该 Run 值。
- 不实现卸载器。手动卸载（先通过托盘“退出”）：

  ```powershell
  Remove-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' -Name QuotaCliServer -ErrorAction SilentlyContinue
  Remove-Item -Recurse -Force "$env:LOCALAPPDATA\Programs\QuotaCliServer"
  Remove-Item -Recurse -Force "$env:LOCALAPPDATA\QuotaCliServer"
  Remove-Item -Recurse -Force "$env:APPDATA\QuotaCliServer"
  ```

  执行前请先退出托盘进程。配置目录是 `%APPDATA%\QuotaCliServer`，日志和运行数据在
  `%LOCALAPPDATA%\QuotaCliServer`。

### Windows 防火墙

监听 `0.0.0.0:8787` 时，Windows 首次可能弹出防火墙提示，请允许“专用网络”访问即可。
程序不会提权、不会修改系统防火墙规则；如果设备连不上，先检查该提示和 Windows 防火墙设置。

## 托盘

正常情况下只有托盘图标，没有控制台、主窗口或安装向导。

- **左键**：不打开窗口，也不弹菜单（程序显式吞掉了左键事件）。
- **右键**：显示菜单：
  - `复制设备地址`
  - 分隔线
  - `打开配置文件夹`
  - `打开日志`
  - 分隔线
  - `退出`
- **工具提示**：`QuotaCliServer - http://<局域网 IPv4>:<port>`。
  如果端口监听失败，工具提示显示失败提示，详情看日志。
- 只有出错时（安装失败、打开文件失败、剪贴板失败等）才会出现一个错误消息框；正常运行时没有其他窗口。
- 图标内嵌在 exe 中，源文件是 `assets/icon.ico`（额度屏 + 仪表样式）。替换该文件后重新交叉编译即可。
  图标包含 16/20/24/32/48/64 像素的 32 位位图，兼容 `fyne.io/systray` 的 `SetIcon`。
- “复制设备地址”的地址选择规则（多网卡时只选一个首选地址）：
  1. 枚举所有 Up 且非回环网卡上可用的 IPv4 地址，排除回环、未指定、链路本地（169.254/16）、组播。
  2. 有私有地址（10/8、172.16/12、192.168/16）时，优先选支持广播的网卡（普通以太网/Wi-Fi）上的私有地址，
     避免把点对点/VPN 地址当首选。若系统默认路由的本地 IPv4 在这些候选里，选它；否则选网卡索引最小的一个。
  3. 没有私有地址时，选默认路由的本地 IPv4；再不行选第一个可用 IPv4；最后退回 `127.0.0.1`。
  4. 默认路由地址通过 UDP connect 查询路由表得到（不发送任何数据包）。
  5. 服务器监听的是 `0.0.0.0`，所以其他网卡的 IP 也能访问；如果设备应该用另一个网卡的地址，
     直接在设备的 `--cli-server` 里手动填写那个 IP 即可。每次点“复制设备地址”都会重新计算并更新工具提示。
- 剪贴板优先用 Win32 `OpenClipboard`/`SetClipboardData`，失败时退回系统固定工具 `clip.exe`（隐藏窗口）。
- “打开日志”默认用 Notepad，失败时退回系统默认文件关联；“打开配置文件夹”用 Explorer。

## 配置文件

路径：`%APPDATA%\QuotaCliServer\config.json`（Windows；开发模式在 Linux 上用 `os.UserConfigDir()` 下的同名目录）。
文件上限 1 MiB；超过时先用 `stat` 拒绝、再以 `io.LimitReader` 兜底，不会把大文件完整读入内存。
文件不存在时自动创建默认模板；模板内容：

```json
{
  "port": 8787,
  "codex": {
    "path": "",
    "model": ""
  },
  "antigravity": {
    "path": "",
    "gemini_model": "",
    "three_party_model": ""
  },
  "workdir": "",
  "command_timeout_seconds": 180
}
```

| 字段 | 默认值 | 说明 |
| --- | --- | --- |
| `port` | `8787` | 监听 `0.0.0.0:<port>`。合法范围 1–65535；越界回退 8787 并写日志。 |
| `codex.path` | `""` | Codex CLI 可执行文件。空或只写名字时在 `PATH` 中查找 `codex`；也可以填绝对路径（可带空格）。 |
| `codex.model` | `""` | 非空时优先作为 `-m` 传入；空时从模型缓存自动选。 |
| `antigravity.path` | `""` | agy CLI 可执行文件。空或只写名字时在 `PATH` 中查找 `agy`。 |
| `antigravity.gemini_model` | `""` | Gemini 池模型；非空时跳过 `agy models` 自动选择。 |
| `antigravity.three_party_model` | `""` | Claude/GPT 池模型；非空时跳过自动选择。 |
| `workdir` | `""` | 子进程工作目录。空时用当前用户主目录。相对路径相对主目录解析。 |
| `command_timeout_seconds` | `180` | 单次 warmup 的总超时（包含 `agy models` 模型发现），范围 1–86400；越界回退 180 并写日志。**设备侧最多等约 210 秒**：设到 180 秒以上时设备可能先超时并显示失败，但服务器会继续把命令执行完（最多到本项设定值）。设备冷却后重试可能收到 `target ... is already running`（同一 target 仍在执行），会再显示一轮失败，直到抓到窗口已开始或命令结束。 |

规则：

- 缺失文件 → 创建默认模板并用默认值；缺失字段 → 用默认值；部分字段 → 只覆盖给出的字段。
- 坏 JSON、顶层不是对象、空文件、字段类型错误 → **不修改原文件**，写日志，回退到全部默认值，不崩溃。
- 未知字段忽略。`port` / `command_timeout_seconds` 越界时只回退对应字段。
- 字符串路径支持 `~`、`$VAR`、`${VAR}`、`%VAR%` 展开（只读取本机环境变量，不执行任何命令）。
  带路径分隔符的相对路径（包括 CLI 路径）相对用户主目录解析；只有名字的 CLI 路径在 `PATH` 中查找。
- CLI 路径只写可执行文件本身，**不要**在字段里附带参数或引号。Windows 上支持 `.exe`、`.cmd`、`.bat`；
  `.cmd`/`.bat` shim 会自动通过 `cmd.exe` 运行。
- 修改配置后需要重启：托盘“退出”，再启动已安装的 exe（`%LOCALAPPDATA%\Programs\QuotaCliServer\quota-cli-server.exe`）。
- 配置里没有任何 token 或凭据字段；程序不会读取 Codex/agy 的登录凭据文件。

## HTTP 协议

监听地址：`0.0.0.0:<port>`，默认 `0.0.0.0:8787`。纯 HTTP/1.1，无 TLS、无鉴权。

设备使用裸 HTTP/1.1，请求带 `Connection: close`、`Content-Type: application/json`；设备按 HTTP/1.0 或 1.1、合法 HTTP token 字段名、严格 CRLF、显式 `Content-Length` 解析响应，拒绝 `Transfer-Encoding`/chunked、裸 LF、非法控制字符和正文内的原始 NUL。服务器的响应固定是 HTTP/1.1 + `Content-Length` + `Connection: close`。
服务器所有 JSON 响应都带明确的 `Content-Length` 和 `Connection: close`，**不会使用 chunked 传输编码**；
响应头还包括 `Content-Type: application/json; charset=utf-8`、`Cache-Control: no-store`、
`X-Content-Type-Options: nosniff`。JSON 末尾有一个换行，`Content-Length` 按实际字节数计算。

HTTP 超时：`ReadHeaderTimeout` 为 10 秒（只约束读取请求头，不约束命令执行）；`ReadTimeout`、`WriteTimeout`、`IdleTimeout`
都等于 `command_timeout_seconds + 30s`，默认 210 秒，不会比命令超时更早触发。

### `POST /warmup`

请求体（最多 4 KiB）：

```json
{"target":"chatgpt|antigravity-gemini|antigravity-3p","window":"7d"}
```

- `target` 只接受上表三个值，大小写敏感。`claude` 返回 `{"ok":false,"error":"target \"claude\" is not supported by this release"}`；
  其他未知值返回 400 + ok:false。
- `window` 只接受 `"7d"`；字段省略时按 `"7d"` 处理，显式 `""`、`null`、`"5h"` 或其他类型都返回 400 + ok:false。
- 命令失败时，`error` 保持短类别（例如 `codex warmup failed (exit 1)` 或
  `warmup failed`），`detail` 给出脱敏后的内部错误原因、CLI stdout/stderr 尾部摘要；
  设备优先显示 `detail`。两路输出摘要合计最多 300 个 Unicode 字符，`detail` 总长最多
  500 个 Unicode 字符；日志和响应共用 `logging.Sanitize` 的脱敏/控制字符清理。如果
  stdout/stderr 中出现 Authorization/Bearer/sk-/JWT/Google/GitHub/API-key/password
  等敏感标记（包括被空格/换行/制表符切分的情况），从最早触发处到末尾整体替换为
  `<redacted>`；尾部缓冲的截断点落在行中时会丢弃不完整首行，若保留文本中出现
  凭据标记则整段摘要不返回。
- 请求体必须是单个 JSON 对象，不允许重复字段（同一个 `target`/`window` 出现两次会被拒绝）、未知字段、尾随数据或错误类型。
- 必须带 `Content-Type: application/json`（允许 `; charset=utf-8`）；否则返回 415。带 `Origin` 头的浏览器请求返回 403（设备不发送 `Origin`）。这是对无鉴权接口的浏览器跨源误触发硬化，不替代局域网使用边界。

响应（状态码 + body）：

| 情况 | 状态码 | body |
| --- | --- | --- |
| 命令成功（子进程退出码 0） | 200 | `{"ok":true}` |
| 命令失败、找不到 CLI/模型、工作目录不可用、超时 | 200 | `{"ok":false,"error":"...","detail":"..."}`；`detail` 是脱敏、限长的诊断明细 |
| 同一 target 正在执行 | 200 | `{"ok":false,"error":"target <target> is already running"}` |
| `claude`（本轮未实现） | 200 | `{"ok":false,"error":"target \"claude\" is not supported by this release"}` |
| JSON 格式错误、未知字段、尾随数据、未知 target、非法 window | 400 | `{"ok":false,"error":"..."}` |
| 请求体超过 4 KiB | 413 | `{"ok":false,"error":"request body too large"}` |
| 缺少/非 `application/json` 的 Content-Type | 415 | `{"ok":false,"error":"Content-Type must be application/json"}` |
| 带 `Origin` 头（浏览器跨源请求） | 403 | `{"ok":false,"error":"browser origins are not accepted"}` |
| 来源地址不是私有/回环/链路本地/CGNAT | 403 | `{"ok":false,"error":"request source is not a private or loopback address"}` |
| 方法不对 | 405 | `{"ok":false,"error":"..."}`，带 `Allow` |
| 未知路径 | 404 | `{"ok":false,"error":"not found"}` |

并发与取消行为：

- 每个 target 同一时刻只启动一个子进程；同一 target 的第二个请求立即得到 `already running`，不会排队或并发执行。
- 不同 target 可以同时执行（例如 `chatgpt` 和 `antigravity-3p`）。
- 子进程绑定到服务器的生命周期，而不是单个 HTTP 连接：设备提前断开也只会让设备收不到结果，
  服务器仍会把这次 warmup 执行完（最多 `command_timeout_seconds`），这样即使设备超时，窗口仍可能已经开始。
  托盘“退出”或服务器关闭会取消正在执行的命令并杀掉子进程。
- 每个 warmup 的总超时是 `command_timeout_seconds`，`agy models` 模型发现和正式的 agy 调用共用这个预算。

### `GET /health`

返回：

```json
{"ok":true,"service":"quota-cli-server","targets":["chatgpt","antigravity-gemini","antigravity-3p"]}
```

只用于检查和调试，不需要配置。

### 来源限制

因为没有鉴权，服务器只接受以下来源地址（`RemoteAddr`）：

- IPv4/IPv6 回环（127.0.0.0/8、::1）
- 私有地址（RFC 1918：10/8、172.16/12、192.168/16；IPv6 ULA：fc00::/7）
- 链路本地（169.254/16、fe80::/10）
- CGNAT 100.64.0.0/10（某些覆盖网络使用）

其他来源（公网地址、测试网段、无法解析的地址）一律 403。它只是无鉴权场景下的额外收紧，
**不能替代防火墙**：不要把 8787 端口暴露到公网，也不要在路由器上做端口转发。设备正常情况下在局域网内，
当前服务器只绑定 IPv4 `0.0.0.0`，设备 URL 也只接受 IPv4/主机名，因此 IPv6 来源判断是防御性代码；
本轮不提供 IPv6 访问入口，如需支持要同时改监听和设备 URL 解析。
来源地址是私有 IPv4，会被接受。反向代理如果跑在本机，来源是回环，也会被接受。
如果设备所在网络使用公网地址段，需要改代码或网络配置才能访问，当前没有配置开关。

### 手动验证示例（Windows cmd.exe）

```bat
curl.exe -sS "http://192.168.50.10:8787/health"
curl.exe -sS -X POST "http://192.168.50.10:8787/warmup" ^
  -H "Content-Type: application/json" ^
  -d "{\"target\":\"chatgpt\",\"window\":\"7d\"}"
```

PowerShell 中把最后一个参数写成单引号即可：

```powershell
curl.exe -sS -X POST "http://192.168.50.10:8787/warmup" -H "Content-Type: application/json" -d '{"target":"chatgpt","window":"7d"}'
```

设备配置示例：`--cli-server http://192.168.50.10:8787`（不要加 `/warmup`，设备会自己拼）。

## 内置命令与 target

### `chatgpt`（Codex CLI）

执行：

```text
codex exec --ephemeral --json --skip-git-repo-check --disable hooks --sandbox read-only ^
  -c model_reasoning_effort=low [-m <model>] "ok"
```

（实际以 argv 数组执行，没有 shell 字符串；上面的 `^` 只是 Windows 命令行换行写法。）

- 模型优先级：`codex.model` 非空优先；否则读 `%USERPROFILE%\.codex\models_cache.json`
  （即 `~/.codex/models_cache.json`）。读不到、格式不对或没有预算档条目时省略 `-m`，让 CLI 用默认模型。
- 自动选模型沿用 windowping 的 `cheapest_model` 思路：
  - 条目必须有非空 `slug`；`visibility` 缺失/null 或为 `"list"` 才可见。
  - 在 `description` 或 `slug`（转小写）中查找预算档标记：
    `affordable`、`cheap`、`low cost`、`low-cost`、`mini`、`luna`。
  - 在匹配条目中选 `priority` 最大的；`priority` 不是整数时按 0 处理。
  - priority 相同时选 `slug` 字典序更小的。选不出返回空，省略 `-m`。
  - 这里的模型缓存是只读的模型目录，不是登录凭据。
- 环境变量：追加 `NO_COLOR=1`。
- 工作目录：`workdir` 或用户主目录。退出码 0 视为成功。
- 该缓存位置是固定 `~/.codex/models_cache.json`，不读取 `CODEX_HOME`；如果你使用了自定义 Codex 主目录，
  请直接设置 `codex.model`。
- Codex CLI 的参数（尤其是 `--ephemeral`、`--disable hooks`、`--sandbox read-only`）随 CLI 版本变化，
  这里按 windowping 的当前写法固定；如果真实 CLI 不再接受这些参数，命令会失败并在日志里记录目标、退出码和耗时（不记录子进程输出）。

### `antigravity-gemini` 与 `antigravity-3p`（agy CLI）

先确定模型，再执行：

```text
agy -p "hi" --model <id> --output-format json
```

- 模型优先级：
  - `antigravity-gemini`：`antigravity.gemini_model` 非空优先；否则 `agy models` 自动选 Gemini 池。
  - `antigravity-3p`：`antigravity.three_party_model` 非空优先；否则 `agy models` 自动选 Claude/GPT 池。
- `agy models` 要求 **agy 1.1.12+ 的制表符输出**：每行 `<id>\t<label>`。
  解析时去掉 ANSI 序列、兼容 CRLF，忽略空行、没有制表符的进度/噪声行、非法 id 行和重复 id。
  如果你安装的 agy 仍输出空格对齐的旧格式，程序会明确失败并提示设置模型配置；这时请升级 agy 或直接配置模型。
- 自动选择规则（参考 magpie 的 `agy_warmup.go`）：
  - Gemini 池：id 前缀 `gemini-`（大小写不敏感）。
  - Claude/GPT 池：id 前缀 `claude-` 或 `gpt-`。
  - 权重从 4 开始：出现 `flash`/`lite`/`oss`/`haiku`/`mini`/`nano` 词根时减 2（多个词根也只减一次，按 magpie 逻辑）；
    最后一个词是 `low`/`minimal` 时减 1，是 `high`/`xhigh`/`max` 时加 1。
  - 按权重、id 长度、id 字典序三层排序，完全确定；同权重优先更短的 id，再优先字典序更小的。
  - 池内没有任何模型时明确失败（不会调用 agy 正式命令），错误中提示对应的配置字段。
- 模型列表在内存中缓存 5 分钟（按解析后的 agy 可执行文件路径区分）；设置显式模型时绕过列表查询。
- 环境变量：追加 `NO_COLOR=1` 和 `AGY_CLI_NONINTERACTIVE_HEADLESS=1`。
- 工作目录：`workdir` 或用户主目录；退出码 0 视为成功。
- 不传 `--dangerously-skip-permissions` 或交互/危险权限参数；不传 `--print-timeout`，超时完全由服务器控制。
- `agy` 与 `codex` 都是通过标准输入关闭（NUL）、隐藏窗口的子进程运行。

### 不支持 `claude`

服务器认得 `claude`，但不会执行任何命令，返回 200 + `ok:false`。
设备侧也已决定跳过 `claude:7d`，所以正常流程不会发送这个 target。未知 target 返回 400 + ok:false。

### Windows `.cmd`/`.bat` shim

`codex` 和 `agy` 在 Windows 上经常是 npm 生成的 `.cmd` shim。CreateProcess 不能直接执行批处理，
服务器在解析到 `.cmd`/`.bat` 时改为：

```text
cmd.exe /d /e:on /v:off /s /c "<已转义的命令行>"
```

转义采用修复 BatBadBut 之后的 cross-spawn 7.1.0 / Rust 风格：

- 批处理路径和每个参数单独加双引号；参数内双引号写成 `""`。
- 每个 `%` 替换为 `%%cd:~,%`，阻止 `%VAR%` 展开（所以 `/e:on` 打开命令扩展）。
- `/v:off` 强制关闭延迟展开；`/d` 跳过 AutoRun。
- 路径或参数中出现 CR/LF/NUL 会直接拒绝（无法安全通过 cmd.exe）。

只有目标路径确实是 `.cmd`/`.bat` 才走 cmd.exe；`.exe` 直接启动。HTTP 请求只能选 target，
不会把请求内容拼进参数。模型 id 只允许 `[A-Za-z0-9][A-Za-z0-9._:/@+-]*`（最多 128 字符），
配置里的 CLI 路径会做基本检查，并且是本地用户自己的配置，不是设备可控输入。

### 超时与进程树

- 单次 warmup 超过 `command_timeout_seconds` 视为失败，杀掉子进程树。
- Windows：把子进程放入 Job Object，设置 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`；
  取消时关闭 Job 即可结束 cmd.exe 及其所有后代。极少数无法加入 Job 的情况会退回
  `taskkill /T /F /PID <pid>`，再直接杀进程。所有辅助进程也使用 `CREATE_NO_WINDOW`。
- 非 Windows 开发模式：子进程单独成进程组，取消时杀掉整个进程组。
- 限制：Job Object 在子进程启动后才附加，在附加完成前的极短窗口内如果子进程已经派生后代，那些后代不一定在 Job 里。
  实机应验证超时后没有残留 `node`/`agy` 进程。

### 依赖和账号

- Windows 10/11 x64。
- Codex CLI 已安装并已在本机登录（ChatGPT 订阅账号）。`codex` 或 `codex.path` 指向它。
- Antigravity agy CLI 已安装并已在本机登录，建议 1.1.12+（支持 TSV `agy models`）。`agy` 或 `antigravity.path` 指向它。
- **设备上显示的账号和 Windows 上 Codex/agy 登录的账号必须是同一订阅**，否则初始化的是另一个账号的窗口，
  设备侧抓到的用量不会变化。
- 服务器不读、不保存、不打印 Codex/agy 的登录凭据；只读 `~/.codex/models_cache.json` 并执行 `agy models`。
- 需要自己执行过交互式 `agy` 完成认证；无终端环境未认证时 agy 会报错退出，服务器按失败处理。
- 不需要 administrator 权限；不修改防火墙规则。

## 日志

- 路径：`%LOCALAPPDATA%\QuotaCliServer\logs\server.log`（Linux 开发模式：`os.UserCacheDir()/QuotaCliServer/logs/server.log`）。
- 托盘菜单“打开日志”打开当前日志文件。
- 每行格式：`<本地时间，带时区偏移> <INFO|WARN|ERROR> <消息>`。例如：

  ```text
  2026-12-20T18:00:00.000+08:00 INFO HTTP server listening on 0.0.0.0:8787
  2026-12-20T18:00:01.000+08:00 INFO warmup target=chatgpt result=ok exit_code=0 model=gpt-5.4-mini duration=812ms
  2026-12-20T18:00:02.000+08:00 ERROR warmup target=antigravity-3p result=failed exit_code=7 model=claude-haiku-4-5 duration=1.4s error="agy warmup failed (exit 7)"
  ```

- 记录：启动/停止、配置路径和警告、HTTP 监听失败、监听地址、托盘就绪、每个 warmup 的 target、结果、退出码、使用的模型和耗时、
  结构化失败原因（目标、退出码/超时/启动失败原因、脱敏后的子进程 stdout/stderr 尾部摘要；耗时在 duration 字段，HTTP 响应不含耗时）、被拒绝的请求（不记录请求体）、
  单实例锁失败、自安装/启动项失败、剪贴板/打开文件失败、标准库 `log`（包括 systray 内部错误）。
- `exit_code` 是子进程退出码；预检失败和启动失败记为 -1；超时/取消被杀时记录平台终止码（Unix 通常 -1，Windows 通常是 1），
  具体以同一条日志里的 `error` 为准。
- `/warmup` 的 `error` 仍只回传短的结构化失败类别（退出码/超时/启动/取消/等待/
  `agy models` 失败，固定类别 + 受控目标/退出码）；其他内部错误在 `error` 中统一为
  `warmup failed`。新的 `detail` 字段回传内部错误详情和 Codex/agy 的 stdout/stderr
  尾部摘要（两路合计最多 300 个 Unicode 字符），经过 `logging.Sanitize`（先去掉
  ANSI/控制字符再按凭据形状脱敏、折叠空白）并限长到 500 个 Unicode 字符；完整
  子进程输出仍不写进日志/响应。Codex 模型缓存仍先 stat/限长（1 MiB）再读取。
- 轮转：单文件超过 1 MiB 时轮转，保留 3 个历史文件（`server.log.1`…`server.log.3`），正常时总量有上限。
  如果 Windows 上日志文件被其他程序/杀毒软件占用导致改名失败，会进入 30 秒退避并继续写当前日志（不额外持锁写告警，避免递归），
  这期间的当前日志可能暂时超过 1 MiB；不保证占用期间的严格上限。归档文件的删除/移动失败
  会中止本次轮转、重新打开当前日志并进入退避，不再移动其他归档，避免序号缺口。
- 首次打开日志失败（例如用户缓存目录暂时不可写）不会终止托盘服务：logger 以 `file == nil` 继续构造，
  后续写入每 5 秒尝试重新创建目录并打开文件；恢复后继续落盘。
- 脱敏（尽力而为）：`Authorization: Bearer ...`、裸 Bearer token、`sk-...`/`sk-ant-...`/`sk-proj-...`、
  JWT 形状、Google `AIza...`、GitHub token，以及 `token`/`access_token`/`refresh_token`/`api_key`/`password`/
  `secret`/`cookie` 等键值；换行折叠成一行。扫描时还会移除空白以发现被空格/换行/制表符切分的
  凭据，一旦发现敏感标记，从该位置到末尾整体替换为 `<redacted>`（因此后续普通文字也会
  被遮盖）；尾部缓冲的截断点落在行中时会丢弃不完整首行，若保留文本中出现凭据标记则
  整段摘要不返回。**不要依赖它作为唯一保护**，不要把日志发给
  不受信任的人；程序本身不读取登录凭据。
- 失败时会记录并在 `detail` 中返回脱敏、限长的子进程 stdout/stderr 尾部摘要；成功时的
  完整子进程输出不记录、不回传。`detail` 可能包含本机路径和 CLI 错误文本，接口只在
  局域网使用，不要把端口暴露到公网。

## 开发模式（Linux / macOS）

非 Windows 入口不显示托盘、不做自安装/开机启动，直接启动同一个 HTTP 服务和命令引擎，便于测试：

```sh
cd cli-server
GOCACHE="$PWD/../.tools/gocache" GOPATH="$PWD/../.tools/gopath" \
  ../.tools/go/bin/go run . -config /tmp/quota-config.json -listen 127.0.0.1:8787 -log /tmp/quota-server.log
```

- `-config`：配置文件路径；默认用 `os.UserConfigDir()/QuotaCliServer/config.json`
  （Linux 通常是 `~/.config/QuotaCliServer/config.json`）。
- `-listen`：覆盖监听地址；默认用配置里的端口绑定 `0.0.0.0:<port>`。
- `-log`：日志路径；默认用 `os.UserCacheDir()/QuotaCliServer/logs/server.log`
  （Linux 通常是 `~/.cache/QuotaCliServer/logs/server.log`）。
- 仍然执行同样的私有/回环来源限制；用本机回环 `127.0.0.1` 或私有地址访问即可。
- 测试时把 `codex.path`、`antigravity.path` 指向假脚本即可，例如：

  ```json
  {
    "codex": {"path": "/tmp/fake-codex.sh", "model": "fake"},
    "antigravity": {"path": "/tmp/fake-agy.sh", "gemini_model": "gemini-fake", "three_party_model": "gpt-fake"},
    "command_timeout_seconds": 10
  }
  ```

  假的 agy 需要在参数为 `models` 时输出 TSV（如果不想设显式模型）。不要在这个模式下连真实 Codex/agy 做测试。

Windows 构建不包含这个入口，只包含托盘入口（见文件上的 `//go:build`）。

## 构建与测试

工具链说明：本环境系统 Go 1.27.4 在 Windows 目标缺包；请使用仓库内 `.tools/go` 的 Go 1.25.5，
并指定可写的 `GOCACHE`/`GOPATH`。`.tools/` 不提交。Windows 上可以直接用本机 Go 1.25+，
把下面的 `../.tools/go/bin/go` 换成 `go` 即可。

```sh
cd cli-server
export GOCACHE="$PWD/../.tools/gocache"
export GOPATH="$PWD/../.tools/gopath"

# 跨平台测试（Linux）
../.tools/go/bin/go test ./...
../.tools/go/bin/go test -race ./...
../.tools/go/bin/go vet ./...

# Windows 交叉编译（产物在 dist/）
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 ../.tools/go/bin/go build ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 ../.tools/go/bin/go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 ../.tools/go/bin/go build \
  -ldflags "-H=windowsgui" -o dist/quota-cli-server.exe .
```

本次实际结果（2026-12-20，Go 1.25.5，fyne.io/systray v1.12.2，x/sys v0.15.0）：

- `go test ./...`：`config`、`logging`、`netaddr`、`selection`、`server`、`warmup` 全部 ok；根包没有测试文件。
- `go test -race ./...`：全部 ok。
- `go vet ./...`（Linux 与 GOOS=windows）：无输出。
- Windows exe：`dist/quota-cli-server.exe`，11,218,944 字节，`PE32+ executable for MS Windows 10.00 (GUI), x86-64`。
- 单元测试全部使用假 CLI 脚本（shell）；没有调用真实 Codex/agy，也没有访问真实模型服务。
- 依赖 POSIX shell 的假 CLI 执行用例和个别 POSIX 路径用例，在原生 Windows 上运行 `go test` 时会跳过（skip），
  在 Linux/macOS 上执行。Windows 的功能验证走下面的实机清单。
- 开发模式手工联调（假 codex）：`GET /health` 返回 200；
  `POST /warmup {"target":"chatgpt","window":"7d"}` 返回 200 `{"ok":true}`，响应头有 `Content-Length: 12`、
  `Connection: close`，无 chunked；`claude` 返回 200 ok:false；坏 JSON 返回 400 ok:false。

测试覆盖点：

- 配置：默认值、模板创建、部分字段、坏 JSON/非对象/空文件回退且不改原文件、越界回退、未知字段忽略、路径展开。
- 模型选择：Codex 缓存的预算标记/可见性/priority/平局/数组根/异常输入；agy TSV 解析、噪声/ANSI/CRLF、
  Gemini/3p 池过滤、权重、短 id、确定性、无候选。
- 命令：Codex/agy 参数、模型覆盖、环境变量、工作目录、假 CLI 成功/失败/超时、输出脱敏、
  不存在可执行文件、非法模型、缺失工作目录、`.cmd`/`.bat` 转义与 cmd 包装（纯函数）。
- HTTP：成功、命令失败、坏 JSON、过大 body、target/window 白名单、claude、方法、未知路径、health、
  来源地址限制、同一 target 并发拒绝、不同 target 并行、客户端断开后继续、关闭时取消、真实监听器响应头/无 chunked。
- 日志：格式、脱敏、换行注入、轮转、nil logger、目录打开错误。

## 安全说明

- **无鉴权**是用户明确选择。只有 target/window 两个字段，服务不返回敏感数据；但仍应只在局域网内使用，
  Windows 防火墙放行“专用网络”，不要做公网端口转发。
- 额外做了私有/回环/链路本地/CGNAT 来源限制（见上）；没有 TLS。请求和响应不含凭据。
- 服务器不读 Codex/agy 登录凭据；只读模型目录和执行内置命令。不记录请求体，不记录成功时的子进程输出。
- 不执行任意 shell 字符串：target 是白名单，参数固定，只有本地配置的 CLI 路径和模型 id 可变；
  模型 id 做严格字符集校验；Windows shim 使用转义后的 raw command line。设备不能修改这些路径或参数。
- 配置由当前用户可写，等价于信任当前用户：能改配置的人可以把 CLI 路径指向任意程序。不要共享 Windows 账号。
- 自安装只写当前用户的 `%LOCALAPPDATA%`、`%APPDATA%` 和 HKCU Run；不提权、不改防火墙规则、不安装服务。
- 子进程用隐藏窗口运行；错误消息框只在失败时出现。
- 日志脱敏是模式匹配，不是完整数据防泄漏；真实 CLI 的错误文本可能带内部信息。分享日志前先检查。
- 托盘图标只是标识；不要把它当作安全状态指示。

## Windows 实机验证清单

以下需要在 Windows 10/11 x64 上由人工执行；Linux 环境只能验证协议、逻辑和交叉编译。

1. **自安装**：把 exe 放到下载目录双击。确认没有控制台、主窗口、安装向导；托盘图标出现；
   原进程退出；`%LOCALAPPDATA%\Programs\QuotaCliServer\quota-cli-server.exe` 存在；原下载文件可删除。
   检查启动项：
   `reg query "HKCU\Software\Microsoft\Windows\CurrentVersion\Run" /v QuotaCliServer`
   值应为带引号的已安装路径。确认没有以管理员身份运行。
2. **单实例**：在托盘运行时再双击安装好的 exe（或下载的 exe），确认不会出现第二个托盘图标；
   再次运行下载的新 exe 不会覆盖正在运行的 exe（升级前必须先“退出”）。
3. **托盘**：左键不弹菜单、不打开窗口；右键出现四项；工具提示显示 `http://<LAN IP>:<port>`；
   “复制设备地址”粘贴出正确地址；“打开配置文件夹”打开 `%APPDATA%\QuotaCliServer`；
   “打开日志”打开日志；“退出”后托盘消失、进程退出。
4. **开机启动**：注销/重启后确认托盘自动出现；检查 Run 值仍在。
5. **防火墙**：首次监听弹窗选择允许专用网络；用另一台局域网设备访问 `/health` 和 `/warmup`，
   确认有响应、有 `Content-Length`、`Connection: close`、无 chunked；确认不需要管理员权限。
6. **配置**：删除/重命名 `config.json` 后启动确认创建模板；写坏 JSON 确认日志报错、服务仍用 8787 启动且文件未被覆盖；
   修改 `port`、`workdir`、`codex.path`、`codex.model`、`antigravity.*`、`command_timeout_seconds` 后重启确认生效；
   尝试一个不存在的 `codex.path` 和 `workdir` 看是否得到清晰失败。
7. **假 CLI（`.cmd` shim）**：在 Windows 上把 `codex.path` / `antigravity.path` 指向假的 `fake-codex.cmd` / `fake-agy.cmd`，
   假脚本把 `%*` 和 `%CD%` 写入文件并返回 0/非 0/睡眠。确认：
   - `chatgpt` 收到 `exec --ephemeral --json --skip-git-repo-check --disable hooks --sandbox read-only -c model_reasoning_effort=low [-m ...] ok`；
   - `antigravity-gemini`/`antigravity-3p` 收到 `-p hi --model ... --output-format json`，`agy models` 先被调用且 TSV 解析正常；
   - 子进程没有控制台窗口；
   - 非 0 退出、缺失模型、超时都返回 200 + ok:false；超时后没有残留子进程；同一 target 并发返回 already running。
8. **真实 Codex**：本机 `codex login` 完成；把 `chatgpt:7d` 加入设备 rows 并配置 `--cli-server`；
   触发 /warmup 后立刻看到窗口开始计时；日志有 `target=chatgpt result=ok exit_code=0` 和实际模型名。
9. **真实 agy**：确认 agy 版本和 `agy models` 的 TSV；登录同一 Antigravity 账号；分别触发 Gemini 和 3p 的 7d 窗口；
   确认对应池的窗口开始，另一个池不被误开。确认设备上账号与 Windows 登录账号是同一订阅。
10. **失败显示**：断开 agy 登录、临时改错模型或设置极短超时，确认设备对应行第二屏显示“自动触发倒计时失败”，
    恢复正常后成功并清除失败状态。
11. **多网卡**：有 Wi-Fi、有线、VPN/虚拟网卡时检查“复制设备地址”选的是否是期望的局域网地址；
    如果不是，在设备端手动填另一个本地 IPv4，确认仍可访问（服务器监听 0.0.0.0）。
12. **日志轮转**：连续触发很多次，确认出现 `server.log.1`…`server.log.3` 且总量有上限；日志中无 token/凭据。
13. **卸载**：退出托盘，执行上面的卸载命令，确认启动项和目录被清除，防火墙没有遗留规则（程序没有创建）。
14. **Claude**：确认服务器收到 `{"target":"claude"}` 返回 ok:false 且不执行任何命令；设备侧不会发它。

## 已知未验证项与限制

- 托盘/右键菜单/左键行为/工具提示/图标渲染（依赖 `fyne.io/systray`）没有在真实 Windows 桌面验证。
- 自安装复制、HKCU Run 写入、单实例互斥量、登录自启动、注销/重启行为没有实机验证。
- 剪贴板 Win32 路径（`OpenClipboard(GetDesktopWindow())` 作为 owner）和 `clip.exe` 回退没有实机验证。
- Windows Job Object 进程树回收、cmd.exe .cmd shim 的 raw command line、taskkill 兜底没有实机验证；
  实机清单第 7 项要重点确认超时后无残留子进程、参数完整。转义算法移植自 cross-spawn 7.1.0 / Rust，但本仓库未在 Windows 上跑过。
- 真实 Codex CLI/agy CLI 的参数兼容性、`models_cache.json` 的当前字段形状、`agy models` 的 TSV 格式没有用本机真实安装验证；
  如 CLI 更新导致失败，先看日志并调整内置命令或显式配置模型。
- `agy models` 若实际输出不是制表符分隔，会失败并提示；当前按任务要求的 1.1.12+ TSV 格式实现。
- Codex 的模型缓存位置固定为用户主目录下的 `.codex/models_cache.json`，不使用 `CODEX_HOME`；
  可通过 `codex.model` 绕过。
- 来源地址限制只允许私有/回环/链路本地/CGNAT；如果设备所在的局域网地址段是公网地址，会被 403 拒绝。
- 多个 Windows 用户会话同时运行时，各自的实例都会尝试监听同一个 8787 端口；后启动者监听失败，只显示带错误提示的托盘。
- 没有统一错误通知/重试队列；失败由设备侧重试，服务器不做重试。每次 warmup 之间没有冷却或节流（由设备端控制）。
- 本轮不支持 Claude，也没有 Claude 的模型/命令选择。
- exe 体积约 9.9 MB（未做 `-s -w` 或 UPX 压缩）；未对启动时间/内存做调优。
- 没有安装卸载器、没有自更新器；升级需要先退出旧实例再运行新 exe。
- exe 未做代码签名；Windows SmartScreen 或杀毒软件可能给出警告，需要用户自行判断是否允许。
- 代码中的一些窗口/剪贴板路径无法在 Linux 单元测试中真实执行，只做了编译和静态检查。

## 文件结构

```text
cli-server/
  go.mod / go.sum
  main_windows.go         Windows 入口：自安装、单实例、托盘服务、HTTP 启动
  tray_windows.go         托盘图标、菜单、提示、退出清理
  autostart_windows.go    HKCU Run 启动项
  single_windows.go       命名互斥量
  clipboard_windows.go    Win32 剪贴板 + clip.exe 回退
  winutil_windows.go      消息框、ShellExecute、Notepad
  stdlog.go               标准库 log 转发
  main_other.go           非 Windows 开发入口（无托盘）
  assets/icon.ico         内嵌托盘图标
  dist/quota-cli-server.exe   本地构建产物（.gitignore，不提交；只含 exe，不放凭据）
  internal/config/        配置、默认模板、用户路径
  internal/logging/       日志、轮转、脱敏
  internal/selection/     Codex/agy 模型选择
  internal/warmup/        目标白名单、命令构建、子进程执行、超时与进程树、模型缓存
  internal/server/        HTTP 路由、JSON 协议、来源限制、每 target 互斥
  internal/netaddr/       局域网 IPv4 选择和 URL
```
