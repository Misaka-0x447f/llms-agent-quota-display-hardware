# 多平台额度硬件屏

## 默认显示：ChatGPT 7 天 + deepseek + openrouter

默认 `esp32c3_supermini` 固件显示 **ChatGPT 的 7 天窗口**，下面依次显示
DeepSeek 和 OpenRouter 余额，三行铺满整屏，没有单独的底部状态行。例如（示意数值）：

```text
[O] [3d] Δ-4h 95%      ← 方框是反色徽标：O = OpenAI，G = Google，A = Anthropic
deepseek     12.34
openrouter   56.78
```

屏幕显示哪些行、顺序、窗口和刷新间隔都可以配置，存在设备 NVS 的 `rows` 里，
命令行写法是 `update --rows "..."`，默认是 `chatgpt:7d,deepseek,openrouter`：

```text
rows = chatgpt:7d,deepseek,openrouter        # 默认
rows = chatgpt:7d@5m,deepseek@30s            # 每行单独设刷新间隔
rows = chatgpt:5h,chatgpt:7d,openrouter      # 同一来源占两行（5h 有数据时）
rows = antigravity:7d,antigravity:3p-7d      # Gemini 7d + Claude/GPT 7d
rows = antigravity:3p-5h                     # Antigravity 的 Claude/GPT 5h
rows = chatgpt:7d,deepseek+openrouter        # 合并余额行，省出一行
rows = chatgpt:7d,deepseek                   # 只留两行，居中排列
```

- 来源：`chatgpt` / `claude` / `antigravity` / `deepseek` / `openrouter`，最多 4 行，顺序即行序。
  `gemini`、`agy` 是 `antigravity` 的行别名，回显统一写 `antigravity`。
- `chatgpt`、`claude` 可带窗口 `:7d` 或 `:5h`（省略为 `7d`）；`antigravity` 的
  Gemini 额度写 `:7d`（省略默认），Claude/GPT 额度写 `:3p-7d` 或 `:3p-5h`；
  余额来源不写窗口。
- 合并余额行写 `deepseek+openrouter`（固定组合与顺序，不能带窗口），一行左右两端
  显示 `ds` 金额和 `or` 金额（布局见下文）；它要求每个平台最多 1 个 key，任一平台有
  2 个及以上 key 时设备会拒绝该配置并保留原配置。
- 每行可用 `@间隔` 覆盖默认节奏：`30s` / `5m` / `1h`，范围 10 秒～24 小时。
  默认窗口类 10 分钟、余额类 50 秒；同一来源占多行时取其中最短的间隔。
- 没列出的来源**不排队、不抓取、不上屏**，凭据仍保留在设备里。
- 行数少于 3 时整体居中（2 行在 28/44 基线，1 行在 36）；4 行时行距压到 14px
  （基线 15/29/43/57），64px 高度才放得下第四行。

每一行都有两个视图，各行同步轮换（每个视图停留 2 秒，一轮 4 秒）：

- 视图 1：该行的数据，也就是上面这张图。
- 视图 2：该行的过期时间和状态词，例如 `deepseek  <50s  请求超时`。

只有出错的行才有视图 2：登录失效、网络错误、请求超时等异常出现时，该行在
视图 1 和视图 2 之间切换，其余行保持数据不动；全部正常时只有视图 1，
屏幕不做任何轮换。过期时间是从该行上次成功获取算起的时长，不足一个刷新间隔
时显示 `<10m`（窗口类默认）或 `<50s`（余额默认）；同一来源占多行时按实际抓取
用的最短间隔判定。显示单位按间隔大小选：不到 1 分钟用秒（`<50s` / `55s`）；能被整分钟/
整小时/整天整除的用对应单位（`<10m`、`12m`、`<1h`、`2h`、`<1d`）；不能整除的
（例如 `@90s`）退回秒，避免写出 `<1m` 这种不成立的阈值。

窗口行（ChatGPT / Claude / Antigravity）左侧将重置倒计时和 Δ 组成一组，剩余百分比
独立贴右对齐。ChatGPT 和 Claude 的 5 小时窗口都会解析；要在屏幕上显示，就把
`chatgpt:5h` 或 `claude:5h` 写进行配置。
平台全名默认使用 6×12 字体左对齐，显示 2 个及以上余额时改用 5×8 字体；
金额使用 7×14 字体，不显示单位，统一右对齐。
某个 key 失败不会拖慢整行：只要还有 key 在正常更新，这一行仍按配置的间隔抓取，
不会因为一个长期失效的 key 把整组退避到 15 分钟。
每个平台最多可配置 4 个 API key：同一平台的多个余额按配置顺序用 `+` 连接，
2 个及以上 key 时每个金额保留一位小数（如 `12.0+24.0`），单个 key 仍保留两位
小数（如 `12.34`）。key 较多、整行放不下时金额字体逐级缩小；仍放不下时省略
平台名。未取得余额的位置显示 `--`；某个 key 请求失败时保留它上次成功的值，
并在平台名后加 `*`，其他 key 继续更新。
合并余额行 `deepseek+openrouter` 左侧 `ds 123.45`、右侧 `or 45.67` 分别贴左右边缘，
右侧 or 组再向右偏 1px，两侧之间按剩余宽度 space-between：标签 `ds`/`or` 用 6×12（放不下时缩到 5×8），
金额 7×14、单 key 两位小数（放不下时逐级缩到 6×12 / 5×8）；缺失的一侧显示 `--`，
陈旧侧在标签后标 `*`。有异常侧时该行进入视图 2，显示失败侧的短名、过期时间和
状态词（两侧都异常时先显示 `ds`）；第一屏仍是 `ds -- or --` 占位，错误只在第二屏。这个模式**不兼容单平台多个账号**：任一平台
配置 2 个及以上 key 时整份配置会被拒绝并保留原配置。
DeepSeek 只读取 CNY 人民币余额，缺失或无效时保留旧值并标记异常，不回退 USD；OpenRouter 显示
账户 `total_credits - total_usage`，其 `/api/v1/credits` 接口要求 management key。
抓取节奏按行配置：默认窗口类 10 分钟、余额类 50 秒，可用 `@间隔` 逐行覆盖
（见上）。各来源独立排队、各自退避，一个失败不会改变另一个的节奏。抓取流程
本身是串行的：同一次刷新里较慢的请求（例如 OAuth 续期）会推迟其他来源的本次
检查，但不会改变它们各自的截止时间；只有 1px 的 loading 动画跑在独立任务里。
Δ 在 ±1 小时内仍按 5 分钟舍入。

```bash
PLATFORMIO_CORE_DIR="$PWD/.pio-core" pio run -d firmware -e esp32c3_supermini
pnpm --dir cli codex-quota-device login --provider chatgpt
pnpm --dir cli codex-quota-device update --rows "chatgpt:7d,deepseek,openrouter"
```

已有 Wi-Fi、Claude、ChatGPT、Antigravity、DeepSeek、OpenRouter 凭据均保留，
切换固件无需清空配置。注意默认 `rows` 只含 `chatgpt:7d,deepseek,openrouter`：
只登录了 Claude 或 Antigravity 的设备，要把 `claude:7d` / `antigravity:7d`
（或 Claude/GPT 的 `antigravity:3p-7d`）加进 `rows`，否则没有可抓取的行。
`login` 默认 Claude，`--provider chatgpt`（兼容别名 `codex`）走 ChatGPT 的
OAuth；`--provider antigravity` 的别名是 `gemini`、`agy`。
`list` 返回 `rows` 回显当前行配置，以及
`deepseek_balance`、`openrouter_balance` 的余额、币种及过期标记。
多个 key 时 `deepseek_balances`、`openrouter_balances` 逐项返回每个 key 的余额，
汇总对象的 `remaining` 是已取得余额的合计。
`rows` 里出现 `deepseek+openrouter` 时该配置要求两个平台各最多 1 个 key，
设备会做权威校验；CLI 在本次同时传入冲突字段时会先在电脑侧报错。
`list` 还回显 `cli_server`、`auto_start`（三个目标的 `failed` / `last_error` /
`retry_in_seconds` / `failed_row`）以及 Antigravity 3p 的两个窗口字段。

## 窗口行显示细节

ESP32-C3 SuperMini + 128×64 I²C OLED 的个人订阅额度显示器。电脑仅用于初次
OAuth 授权、重新登录和配置；正常抓取和续期由 ESP32 自己通过 Wi-Fi 完成，
不需要电脑常驻程序。可选的 7d 窗口自动开始需要一台 Windows 上运行的 CLI 服务器
（见下一节），不配置时完全不影响设备独立运行。

屏幕最多四行，显示哪些行由 `rows` 决定；下面是默认配置（数值仅为布局示意）：

```text
[O] [3d] Δ-4h 95%
deepseek     12.34
openrouter   56.78
```

- 第一行：ChatGPT 7 天窗口，行首方括号显示距重置的剩余时间，右侧是剩余百分比，中间是配速 `Δ`。
- 最多 4 行；4 行时行距从 16px 压到 14px（loading 线离下一行文字只有 1px）。
- 第二、三行：DeepSeek 和 OpenRouter 余额。
- 换成 `claude:7d` 或 `chatgpt:5h` 时版式相同，只是数据来源/窗口不同。
- 某一行出错时，该行每 2 秒在数据与「过期时间 + 状态词」之间切换一次，
  各行共用同一相位；同一平台多个 key 只有一个失败时，视图 2 显示该 key 的错误，
  视图 1 保留平台名后的 `*`。
- 正在抓取的行会在该行下面显示一条 1px 的进度条（Material 风格的 indeterminate
  高光，从左侧扫到右侧，约 2.4 秒一轮）。它由独立任务驱动，所以 HTTP 等待和
  WiFi 重连期间动画照常走动；哪一行在刷新就只画哪一行，抓完即消失。
- 出错的行会一直显示状态词，不再和数据交替闪烁——没有数据可看时没有第二个视图；
  只有该行已经有数据（或已经有余额）时，才每 2 秒在数据与状态之间轮换一次。
- 时钟还没同步时，窗口行的重置倒计时和配速都显示 `--`，不会把时间戳当成
  天数；NTP 同步后下一帧自动恢复真实值。ESP-IDF 默认不校验证书有效期
  （`CONFIG_MBEDTLS_HAVE_TIME_DATE` 未开启），所以时钟未就绪不影响 HTTPS。

ChatGPT、Claude 的 5 小时窗口和 Antigravity 3p 的 5 小时窗口都会解析，分别出现在
`list` 的 `chatgpt_five_hour` / `five_hour` / `antigravity_3p_five_hour` 里；只有
写进 `rows`（`chatgpt:5h` / `claude:5h` / `antigravity:3p-5h`）时才在屏幕上占一行。
Antigravity 的 Gemini 池仍只解析每周额度（`antigravity:7d`）。

`剩余百分比 = 100 - utilization`。配速以剩余额度折算的可用时间，减去实际
距重置的时间；正值表示额度消耗比时间进度慢，负值表示快。窗口行都绘制配速
（5 小时窗口只有写进 `rows` 时才显示）。
当 Δ 在 −1 小时到 +1 小时之间（含边界），固定以 5 分钟为步长四舍五入：
`+3m → +5m`、`−3m → −5m`，半档 `±2m30s → ±5m`；舍入为零统一显示
`+0m`，边界显示 `±60m`。超过 1 小时沿用原有小时/天格式。
窗口行最左边有一个反色小方块徽标，只容纳一个字母，提示这一行是哪家额度：

| 来源 | 徽标 | 字母来源 |
| --- | --- | --- |
| `chatgpt` | `O` | OpenAI |
| `antigravity:7d` | 整块反色 `G` | Google / Gemini |
| `antigravity:3p-7d` / `3p-5h` | 无外框的 `C` | Claude/GPT 额度池（Claude） |
| `claude` | `A` | Anthropic |

方块 9×12 px，字母镂空（反色）、上下各留 1px 白边，位于重置时间左侧；
重置时间因此整体右移 13px。3p 的 C 徽标不画底块或外框，只用与 Gemini 的 G 相同的 7×14 字体画白色 C；
其他厂商的徽标保持整块反色。
余额行（`deepseek` / `openrouter` / 合并行 `deepseek+openrouter`）没有徽标。

Antigravity 的 **7d** 行（Gemini weekly 或 Claude/GPT 的 3p-weekly）额度用尽
（剩余 0%）时，这一行改显示充值余额，不再画配速（余额低于 minimum **不会**触发
切换：那会让没买 credits 的账号永远看不到配速）：

```text
[G] [5d] 0%    12.34
```

3p 行用的是无外框 C（示意图中的 `[G]` 是 Gemini 徽标）。5h 行用尽后会自行重置，不切换到充值余额。
余额来自 `loadCodeAssist` 的 `availableCredits`（`GOOGLE_ONE_AI`），按
**100 credits = 1 美元** 换算，两位小数、不带 `$`。拿不到余额时右侧显示 `--`，
不把「没有数据」写成 `0.00`。

Antigravity 的 Claude/GPT 额度来自上游 `3p-weekly` / `3p-5h` 桶：未开始的窗口
（例如刚重置后的 3p-5h）`resetTime` 是 `1970-01-01T00:00:00Z`，按未知倒计时显示
（`[5h] Δ-- 100%`），不会显示成 1970 已过期；3p weekly 用尽后上游会把 3p-5h 标成
`disabled`，该行显示 `[--] … --` 占位，不编造 100%。

额度本身不使用进度条（屏幕上唯一的线是抓取时那条 1px loading）。
7 天额度行复用原版额度行布局，整行固定 7×14 字体；百分比与 Δ
间隔 4 像素，Δ 后文字从其起点右移 9 像素绘制，不自动缩小字体。

接口缺失或返回 `null` 的窗口不参与显示：该行画 `[--] … --` 占位，不会整行消失。
百分比存在但重置时间
未知时，行首回退为 `[7d]`，配速显示 `--`。请求失败保留本次
开机以来的最后成功数据及其更新时间；倒计时到零后显示 `[0m]`，百分比仍是最后
采样值，直到下次成功抓取，不会自行假定额度已经恢复。

## 自动开始 7d 窗口（可选，需要 Windows CLI 服务器）

设备只在 `rows` 里已配置的 **7d** 窗口需要初始化时，向 `--cli-server` 配置的
Windows 托盘程序发命令：

- 设备配置：`update --cli-server http://<Windows 局域网 IP>:8787`（不做鉴权；
  `--cli-server ""` 清除并关闭）。URL 只接受 `http://host[:port]`，省略端口时默认
  8787（服务器默认端口）；主机名只含 ASCII 字母、数字、`.`、`-`、`_`（CLI 会按标准
  URL 把 IDN 转 punycode、`%` 转义和 `127.1` 这类数字主机简写规范化后再下发；设备
  串口直接配置只接受规范化后的 ASCII 主机字符集，数字主机只接受标准四段十进制
  IPv4（`127.1`/`0x7f000001`/前导零/末尾点拒绝），推荐用 CLI 配置）；不支持路径、
  查询、fragment、userinfo 和 IPv6。
- 触发条件：窗口缺失（指成功解析的用量响应里缺少这个已配置窗口；整次抓取失败时
  不触发、保持原来的错误状态）、reset 时间未知（含 agy 的 1970）、reset 已过期，或
  剩余 ≥99.5% 且 reset 时间在连续抓取之间后移（滚动未开始）。已开始（reset 在未来）
  或 disabled 不触发；5h 窗口不触发；本轮 Claude 不触发。
- 服务器：单个自包含 Windows exe，第一次运行自动安装到
  `%LOCALAPPDATA%\Programs\QuotaCliServer\`，注册当前用户登录启动，之后只显示
  托盘图标（无控制台、无主窗口）。右键菜单：复制设备地址、打开配置文件夹、打开
  日志、退出；默认端口 8787。首次运行 Windows 防火墙会弹一次允许。
- 服务器内置命令：`chatgpt` 用 Codex CLI（按本地模型缓存选最轻模型，windowping
  同款 `codex exec` 参数，约 12k 输入 tokens/次）；`antigravity-gemini` /
  `antigravity-3p` 用 agy CLI（从 `agy models` 选各自池最轻模型，
  `agy -p "hi" --model <id>`）。Claude 本轮不支持。可选
  `%APPDATA%\QuotaCliServer\config.json` 覆盖端口、CLI 路径、模型、工作目录和
  命令超时（默认 180 秒；设备最多等约 210 秒，调大服务器超时会让设备先判失败，
  但服务器仍会把命令执行完；设备冷却后重试时服务器可能还在执行同一目标并返回
  `already running`，会再显示一轮失败，直到抓到窗口已开始或命令结束）。命令失败
  返回短 `error` 类别（目标、退出码/超时/启动/取消/等待/agy models 失败等；耗时
  只写日志）和脱敏、限长的 `detail` 诊断字段；`detail` 包含内部错误原因以及
  Codex/agy 的 stdout/stderr 尾部摘要（两路合计最多 300 个 Unicode 字符；去掉
  控制字符/ANSI，按日志规则脱敏；`detail` 总长最多 500 字符）。如果摘要中出现
  Authorization/Bearer/sk-/JWT/API key 等敏感标记（包括被空白切分的情况），从
  最早触发处到末尾整体替换为 `<redacted>`；尾部截断点在行中时会丢弃不完整首行，
  保留文本若含凭据标记则整段摘要不返回。
  设备优先显示 `detail`；该字段可能包含本机路径和 CLI 输出，接口仍只接受局域网
  私有来源，不要把端口暴露到公网。
- 失败：只在触发那一行的视图 2 显示固定中文「自动触发倒计时失败」，不闪烁；
  约 5 分钟冷却后，在该来源下一次抓取时自动重试（下一次抓取会被提前到不晚于
  冷却结束）。冷却已到但来源抓取失败时，会在 30 秒后重试来源而不是等常规 10 分钟/
  @24h 退避；多个目标逐目标合并，过期目标不会吞掉仍在未来的目标。成功发送、
  观察到有效 active（reset/消耗变化、窗口已开始）或 disabled 时清除失败；冷却内
  待发送的滚动 reset 仍保留。
- 只改行间隔/顺序或重新提交等价 `cli_server`（省略端口与显式 `:8787`、末尾 `/`、
  scheme 和主机大小写等价）会保留仍需监视目标的失败/冷却（失败行号按新顺序重映射）；
  显式 `:80` 属于另一个端点；移除目标或改变服务器端点才会重置。
- 如果该行来源本身随后又处于异常（登录失效、网络错误、数据异常等），第二屏优先
  显示来源错误；自动开始失败仍保留在 `status.auto_start` 里。这是**行内**优先级：
  顶层 `state` 仍取第一个异常行，不改变行序。
- 成功发送后也保留 5 分钟发送冷却，避免服务器返回成功但窗口暂时还没反映时连续消耗
  额度；`status.auto_start[*].retry_in_seconds` 是当前发送冷却，成功后的非零不代表
  失败。冷却期间若来源又给出新的滚动 reset，会先记为待发送，冷却到期后再发送一次；
  时间窗内出现消耗、disabled 或 reset 变化则丢弃这个待发送状态。成功发送后的等待也
  参与来源失败排期，不会被常规 10 分钟/@24h 退避拖后。
- 设备对每个目标同步等待服务器返回，最长约 210 秒；如果多个目标都需要初始化，
  会依次等待，最坏按目标数累加。期间其他行的抓取会推迟（1px loading 线仍由独立
  任务播放），但自动开始等待和 WiFi 重连等待期间仍会继续处理串口命令；普通 HTTP
  抓取期间串口命令仍可能被推迟，单次命令仍可能因此超过等待上限。CLI 的每个串口
  请求最多等待设备响应 300 秒；`update`/`list`/`fetchNow`/`erase` 各发一次请求，
  `login` 可能先后发 `status` 和凭据请求，最坏是两次等待。超时后请求可能已送达
  设备、设备仍可能继续执行配置修改。
  未配置 `--cli-server` 时行为与之前一致。
- 设备和 Windows 上的 CLI 必须是同一个订阅账号，否则自动开始的是另一个账号的
  窗口。
- 协议、安装、配置、构建和 Windows 实机验证清单见
  [cli-server/README.md](cli-server/README.md)。

## 首次使用或从旧固件升级

1. 按 [firmware/README.md](firmware/README.md) 构建并烧录固件。
2. 安装 CLI 依赖。命令名 `codex-quota-device` 保留以兼容已有使用方式。
3. 配置 Wi-Fi；已有配置可以直接沿用。
4. 运行 `login --provider chatgpt`（或 `claude` / `antigravity`），在电脑浏览器中为设备单独授权。
   选 `claude` / `antigravity` 时还要把对应窗口写进 `rows`（默认配置里没有它们），
   否则设备没有可抓取的行、会显示未配置；`antigravity` 的 Claude/GPT 额度写
   `antigravity:3p-7d` 或 `antigravity:3p-5h`。

```bash
pnpm --dir cli install
pnpm --dir cli codex-quota-device update \
  --ssid '你的 Wi-Fi' \
  --utc-offset +08:00

pnpm --dir cli codex-quota-device login --provider chatgpt
```

改 SSID 而不传 `--password` 时，CLI 会隐藏输入 Wi-Fi 密码。`update` 只更新
指定参数，不触发 OAuth。刷新间隔现在随行配置走（`--rows "...@10m"`），旧的
`--interval` / `--interval-seconds` 参数仍然会被拒绝（`Unknown option`）；旧固件
保存的间隔值留在 NVS 里但不再影响抓取节奏。新固件收到 `refresh_seconds` /
`refresh_minutes` 时会忽略这两个字段（其它字段照常生效）；只发这两个字段的
旧 CLI 会收到「配置字段无效」。

### 多个 API Key

`--deepseek-key` 和 `--openrouter-key` 可以分别独立更新，都可重复传入或用逗号
分隔，每个平台最多 4 个 key：

```bash
pnpm --dir cli codex-quota-device update \
  --deepseek-key 'sk-...甲' --deepseek-key 'sk-...乙' \
  --openrouter-key 'sk-or-...甲,sk-or-...乙'
```

设备按配置顺序逐个请求 key；某个 key 失败时保留它上次成功的余额，其他 key
继续更新。`list` 的 `deepseek_balances`、`openrouter_balances` 数组逐项给出
每个 key 的 `remaining`、`stale` 和币种（不返回 key 本身）。

Claude 用 `login --provider claude`，ChatGPT 用 `login --provider chatgpt`，
Antigravity 用 `login --provider antigravity`（别名 `gemini`、`agy`；Google 账号，
授权后才能读 Gemini 和 Claude/GPT 额度）。
CLI 发起独立的 OAuth 授权，不读取电脑上 Claude Code / Codex CLI 的凭据。浏览器回调地址是 `http://localhost:54545/callback`；无法自动回跳时，
可在 CLI 中粘贴完整回调 URL。可使用 `--no-browser` 自行打开授权页。

获得的访问令牌、刷新令牌和过期时间经 USB 写入设备。CLI 不把它们保存为电脑
文件，也不输出令牌值；诊断仅输出字段名称、大小及脱敏值。登录成功只表示
凭据已写入，是否实际抓取成功以屏幕或 `list` 的状态为准。

旧 Wi-Fi 配置及各平台凭据都保留；屏幕只轮询 `rows` 里列出的来源。没写进
`rows` 的来源（例如默认配置下的 Claude）不再抓取，但凭据还在，改回配置即可
恢复。`erase` 会清除全部设备配置（包括各行凭据）并把 `rows` 恢复为默认。

## 日常操作

```bash
pnpm --dir cli codex-quota-device list
pnpm --dir cli codex-quota-device fetchNow
pnpm --dir cli codex-quota-device erase
```

所有命令自动发现唯一的 Espressif USB 串口；多设备时指定 `--port`。
按设备 `#` 键或执行 `fetchNow` 可请求刷新。手动刷新同样遵守接口限流等待时间
（Claude 的 429 冷却对手动刷新也生效）。

设备端按 `*` 键可手动测试刷新主机：对当前 `rows` 中配置的 7d 目标逐个实际发送
`/warmup`，忽略自动开始的 active/冷却判断，屏幕用纯文本显示测试进度和每个目标结果。
失败原因优先显示服务器返回的脱敏 `detail`，用 K1（上）/ K2（下）在结果页翻页查看；
长错误按每页 3 行分页，最多 64 页。再按 `*` 返回正常屏，`#` 在结果页退出并触发
一次数据刷新。测试不会改动自动开始状态或行配置。

测试进行中和测试结果页显示期间，正常抓取、自动开始、视图轮换和 loading 动画都会暂停；按 `*`
退出，或按 `#` 退出并刷新后，恢复正常循环。

`list` 返回 `rows`（当前行配置的回显，每行都带该行配置的 `@间隔`；同一来源占
多行时实际抓取取其中最短的）、是否已配置、是否需要登录、令牌过期
时间、接口冷却截止时间和用量窗口（`chatgpt_five_hour` / `chatgpt_seven_day`、
`five_hour` / `seven_day` / `antigravity_seven_day` / `antigravity_3p_five_hour` /
`antigravity_3p_seven_day`），不返回凭据；
Antigravity 还回显 `antigravity_configured`、`antigravity_plan`（原始档位名）、
`antigravity_credits`（`present`/`amount`/`minimum`，已换算成美元）、
`antigravity_overage`（Gemini 7d 当前是否已切换到显示余额）和
`antigravity_3p_overage`（Claude/GPT 7d 是否已切换，`antigravity_account` 是登录邮箱）；`usage_provider` 仍固定返回 `claude`
（旧 CLI 兼容字段），行配置以 `rows` 为准。注意串口里的 `used_percent` 是
**已用**百分比，屏幕是**剩余**百分比；`reset_at` 是 Unix 秒。
`chatgpt_status`、`claude_status`、`antigravity_status`、`deepseek_status`、
`openrouter_status` 分别
给出每一行在屏幕上的状态（未列进 `rows` 的来源不回显轮询状态）：
`state` 是状态词（与视图 2 右侧一致），`error_detail` 是错误详情，
`age_seconds` 是过期时间（`-1` 表示这一行还没有过成功记录，`0` 才是刚成功过），
`next_refresh_seconds` 是距下次抓取的秒数。
`next_refresh_seconds: 0` 表示该行当前不在队列里（例如凭据待重新登录，或该行
没有写进 `rows`）。
`view_phase` 是按设备时钟算出的当前相位（没有异常行时固定为 1），不是对屏幕内容的
回读：整屏重画约 0.5 秒，刚跨过相位边界时它可能比画面早一步；没有数据的异常行常驻
视图 2 时，相位值仍会交替。`rows_rotating` 表示是否存在异常行（即是否存在视图 2）；
顶层 `next_refresh_seconds` 是当前显示的行里最早的一次抓取。没写进 `rows` 的来源
仍会回显 `*_status`，但状态被清成「未配置」、`age_seconds=-1`。
顶层 `state` 是「第一个异常行的状态」（含自动开始失败），`last_refresh` 是任一来源
最近一次成功抓取的 Unix 时间，每行自己的新鲜度看 `*_status.age_seconds`。
`cli_server` 是当前自动开始地址；`auto_start` 给出三个目标的 `failed`、
`last_error`、`retry_in_seconds` 和 `failed_row`（只触发那一行会显示失败）。

三套 OAuth（Claude / ChatGPT / Antigravity）都按同一套保护处理：抓取前检查访问令牌，距过期不足 120 秒时先续期，
用量接口返回 401 时最多续期一次；续期前先把「进行中」状态落盘，成功后把新的
access/refresh/expires 作为单个 NVS 值一次写入。断电或网络中断导致结果不确定时，
设备停止自动重放该刷新令牌，显示「登录失效」，需要再次运行 `login`。

ChatGPT 的凭据同样存在单个 NVS 值里；设备断电/重启时若续期结果不确定，`list` 的
`chatgpt_needs_login` 为 `true`（`chatgpt_pending` 表示「进行中」状态还没确认）。
时钟还没同步时无法换算绝对过期时间，设备用单调时钟把主动续期限流到至少
60 分钟一次；access token 真过期时仍由 401 触发续期（同一轮最多一次）。

Claude 的 429 至少等待 5 分钟，并遵守更长的 `Retry-After`；ChatGPT 没有单独解析
`Retry-After`，429/5xx 走下面同一套通用退避（记为已知限制）。其他暂时失败内部
从 30 秒起翻倍，内部退避上限 15 分钟，但实际等待不短于该行的抓取间隔（默认
窗口 10 分钟、余额 50 秒）；配置的间隔超过 15 分钟时，等待时间以间隔为准。Claude 的冷却截止时间跨重启保留，但只有设备时钟已经同步时才认这个
截止时间——时钟还没就绪时按「没有冷却」处理，避免一个过去的截止时间把重试排到
几天以后。失败只影响出错的那一行，其他行按自己的节奏继续刷新。401/403 持续
失败或续期结果不确定时停止自动续期，`list` 中对应来源的
`claude_needs_login` / `chatgpt_needs_login` / `antigravity_needs_login` 为 `true`
（`*_pending` 表示「进行中」状态还没确认）。

## 接口与验证边界

Claude：

- 授权：`GET https://claude.ai/oauth/authorize`
- 授权码交换及续期：`POST https://platform.claude.com/v1/oauth/token`
- 订阅用量：`GET https://api.anthropic.com/api/oauth/usage`
- 用量请求携带 Bearer 访问令牌和 `anthropic-beta: oauth-2025-04-20`。

ChatGPT（Codex CLI 的用量接口）：

- 授权及续期：`https://auth.openai.com/oauth/token`（client ID 与 Codex CLI 相同）
- 用量：`GET https://chatgpt.com/backend-api/wham/usage`
- 请求携带 `Authorization: Bearer` 与 `Chatgpt-Account-Id`；响应
  `rate_limit.primary_window` / `secondary_window` 按 `limit_window_seconds`
  区分 5 小时和 7 天窗口。

Antigravity（Google Cloud Code，与 `agy` 同一套只读接口）：

- **客户端配置不在仓库里**：Antigravity 的 Google OAuth client id / secret 被
  GitHub push protection 当作 secret，所以既不进源码也不进提交。首次使用前复制
  `cli/antigravity-client.example.json` 为 `cli/antigravity-client.json` 并填入真值，
  或设置环境变量 `ANTIGRAVITY_CLIENT_ID` / `ANTIGRAVITY_CLIENT_SECRET`。固件构建时由
  `firmware/scripts/gen_antigravity_client.py` 从同一来源生成
  `firmware/src/antigravity_client.h`（同样在 `.gitignore` 里）；没有配置时设备会报
  「Antigravity 客户端未配置」，不会发出空 client_id 的请求。

- 授权：`https://accounts.google.com/o/oauth2/v2/auth`（回环重定向
  `http://localhost:54545/callback`），续期 `https://oauth2.googleapis.com/token`
- 配额：`POST https://daily-cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary`
- 档位与充值余额：`POST .../v1internal:loadCodeAssist`
- 两个接口都带 `Authorization: Bearer`，并且**必须带对 User-Agent**。实测（2026-11-25，
  真实账号）：只有 `antigravity/hub/2.23.0 windows/amd64` 会返回完整的
  `gemini-weekly` / `gemini-5h` / `3p-weekly` / `3p-5h` 四个桶；纯 `antigravity`、
  `antigravity/1.15.7` 只返回 `3p-*`（Claude/GPT）组，`agy` 或 node 客户端 UA 会被
  `loadCodeAssist` 判成 `UNSUPPORTED_CLIENT`。请求体是 `{}`（有 project 时带
  `{"project": …}`）。
- 配额响应按 `groups[].buckets[].bucketId` 取 `gemini-weekly`、`3p-weekly`、
  `3p-5h`；`remainingFraction` 是**剩余**比例，`resetTime` 是 RFC3339。
  只有 `resetTime` 没有比例的桶表示已耗尽；`resetTime` 是
  `1970-01-01T00:00:00Z` 表示窗口还没开始，按未知倒计时显示。
- Gemini 池只读取每周额度；上游的 `gemini-5h` 不读也不用。Claude/GPT 池读取
  `3p-weekly` 和 `3p-5h` 两个窗口。
- 只认精确的 `bucketId = gemini-weekly` / `3p-weekly` / `3p-5h`：分模型/分档位的
  周桶（如 `gemini-4-argon-weekly`）、`gemini-5h` 不当作组额度；只有这些桶的内容能
  解析为 valid/disabled 时才证明响应可用，并支持「7d 缺失但其他未配置桶可用」的回退。上游把 3p-5h 标成 `disabled`
  （通常是 3p weekly 用尽）时，该窗口显示占位，不编造 100%。
- daily 与 prod 两个通道的公开证据互相矛盾（一个说 daily 缺 Gemini 组、另一个说
  prod 会卡在过期窗口），所以配额先问 daily、缺已配置的窗口时再问 prod。
  已配置窗口至少有一个是有效或 disabled，且不能有已配置窗口损坏；任一已配置窗口
  （含 3p-5h）损坏会让整源显示数据异常并保留旧值。一台主机报告的已配置窗口损坏不会
  被另一台主机「缺失」的快照掩盖，也不会走缺失回退；另一台有完整健康快照时仍可
  直接接管。
  某个窗口缺失但其他已配置窗口可用时，只让缺失窗口显示占位。只配置了 7d（没有
  配置 3p-5h）、这些 7d 都缺失、其他未配置桶（含被忽略的 `gemini-5h`/分模型桶）
  可用（内容必须解析为 valid/disabled）时，只有配置了 CLI 服务器才把该快照作为
  成功交给自动开始；空壳/损坏的 ignored 桶或只有损坏的未配置桶不算可用，未配置
  服务器时仍是数据异常。
  两台主机都不完整时只选一份更完整的快照，**不逐窗口合并**；如果两台互补，缺失的
  那个窗口会显示占位（已知限制，见任务记录）。只有一台主机拒绝 401/403 不算登录
  失效，两台都拒绝才算。
- 充值余额以「拿到带 `GOOGLE_ONE_AI` 的响应」为准：两台主机都明确没有这一项时
  清空上次的值（屏幕显示 `--`）；响应损坏保留旧值，超过 30 分钟没确认过才清空。
  条目里**只有 `minimumCreditAmountForUsage` 没有 `creditAmount`** 表示余额为 0
  （真实响应就是这样），不是坏数据。
- 档位与余额先于配额抓取：配额失败也能在 `list` 里看到 `antigravity_plan` / 额度。
- 切换只看 7d 额度是否用尽：还有剩余时一律正常显示百分比和配速，余额不足也不会
  切换；用尽后才显示余额（此时百分比自然是 0%）。5h 行不切换到余额。
- Google 的 installed-app 客户端**不能**用设备码（`/device/code` 返回
  `Invalid client type`），所以和 Claude / ChatGPT 一样走浏览器回环授权。

授权参数参考 [CLIProxyAPI 的 Claude 实现](https://github.com/router-for-me/CLIProxyAPI/blob/main/internal/auth/claude/anthropic_auth.go)，
用量结构及表单续期参考 [CodexBar 的 Claude 实现](https://github.com/steipete/CodexBar/blob/main/docs/claude.md)。
使用 Claude Code 的公共 OAuth client ID，授权范围包含用量接口所需的
`user:profile`；它不是本仓库注册的独立 OAuth 应用。`claude setup-token`
生成的推理令牌不能替代本流程。

这些客户端接口没有本项目可依赖的长期兼容性保证。上游 OAuth 防护是否接受
ESP32 的 TLS 客户端，需要实际设备授权后验证；电脑端成功不等于设备续期成功。
板上验收应覆盖：首次抓取、设备自行续期、用新令牌抓取、正常断电重启后继续抓取。

## 开发验证

```bash
pnpm --dir cli check
PLATFORMIO_CORE_DIR="$PWD/.pio-core" pio test -d firmware -e protocol_native
PLATFORMIO_CORE_DIR="$PWD/.pio-core" pio run -d firmware -e esp32c3_supermini
python3 firmware/scripts/sync_ui_glyphs.py --check
```

原生协议测试在电脑上执行与固件相同的解析代码，覆盖 UTC/时区/闰日、可选窗口、
非法响应保留旧数据及 `Retry-After`、行配置语法与布局（含 `gemini`/`agy` 别名、
`antigravity:3p-7d`/`3p-5h`、`deepseek+openrouter`、合并行多 key 冲突）、ChatGPT
用量窗口映射、Antigravity 的多池桶/1970/disabled/档位/充值余额解析与徽标排版、
自动开始 7d 窗口的触发判断（含滚动 reset）和 CLI 服务器 URL/响应解析。
测试不需要登录，也不调用上游服务。

Windows CLI 服务器有独立的 Go 测试和交叉编译命令，见
[cli-server/README.md](cli-server/README.md)。
