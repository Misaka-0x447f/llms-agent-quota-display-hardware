# 任务记录：设备端星号键手动测试刷新主机

## 当前阶段与下一步

- 阶段 3（实施、验证、审查）完成：星号手动测试第 1～3 轮、错误回传增强第 1～5 轮
  均已处理，最后两轮针对性复核确认无严重问题；固件已构建并烧录。
- 下一步：用户把新 Windows exe 部署到刷新主机并重启，然后在设备上按 `*` 实测错误
  明细。用户 2026-12-24 已确认“先这么提交”，本版提交并推送；当前设备已是最终固件，
  Windows 主机仍未运行新 exe。
- 用户 2026-12-23 在看完“自动开始/刷新主机配置”说明后提出：
  - “是不是少了开机自启动？”
  - “设备端需要一个手动执行的按钮。先写死星号？”
  - “点星号，显示测试进度以及结果，用纯文本就行。”
  - “实际执行；要显示，且希望能上下翻页，也就是用上剩下的两个按钮。”

## 已确认的需求

- 固定用 K4 `*` 键触发手动测试，不做可配置映射。
- 实际向刷新主机逐个 `POST /warmup`，不只是测连通性。
- 测试当前 `rows` 中配置的、服务器支持的 7d 目标（`chatgpt:7d`、`antigravity:7d`、
  `antigravity:3p-7d`）；按 rows 顺序去重，忽略自动开始的 active/冷却判断。测试不改
  自动开始状态机。
- 测试期间显示进度，结果用纯文本；失败时显示具体原因。
- K1（上）/ K2（下）用于结果页上下翻页；K3 `#` 仍保留手动刷新额度的用途。
- 结果页保留，再按 `*` 返回正常屏；`#` 在结果页退出并触发一次数据刷新。
- 无 `cli_server` 或无 7d 目标时显示原因页。

## 结果页设计

- 每页 4 行：标题/页码行（top=4），正文 3 行（top=18/32/46），字体与现有 UI 一致
  （ASCII 6×12，中文 12×12）。
- 测试中：标题 `刷新主机测试 i/n`，正文是各目标状态（`测试中`/`--`/`成功`/`失败`）。
- 测试结束第 1 页：标题 `测试结果`，右侧 `1/N`；正文列出各目标 `成功`/`失败`。
- 每个失败目标追加若干页失败原因页：标题 `<目标> 失败原因`，右侧页码；正文按
  128px 宽度换行，每页 3 行。失败原因为空时显示固定兜底文案。
- K1/K2 在结果页按页切换，边界停在第一/最后一页，不循环。
- 一次测试的进度页只有一个，翻页只在结果页有效；阻塞的 `/warmup` 期间不处理按键。

## 保留行为

- `#` 键在正常模式仍然触发手动刷新；测试结果页按 `#` 先退出测试再刷新。
- K1/K2 在正常模式没有行为变化（仍空闲）。
- 测试期间暂停正常抓取、自动开始触发和 loading 动画，防止后台抓取覆盖测试页。
- 自动开始状态、凭据、行配置和 NVS 不因测试改变；测试成功/失败不写入
  `status.auto_start`。
- 不改动刷新主机协议、URL 解析和服务器端行为。

## 验收/验证

1. 未配置 `cli_server`：按 `*` 显示“未配置刷新主机”；按 `*` 返回。
2. 有 3 个 7d 目标：按 `*` 依次实际执行三个 `/warmup`，进度逐项更新，结果页列出三项。
3. 失败目标存在具体原因；K1/K2 可翻到失败原因页并翻回；页码正确。
4. `#` 在正常模式刷新额度，在结果页退出并刷新。
5. 测试期间没有正常抓取/自动开始/loading 线覆盖测试页。
6. 原有固件 168 项测试和新增 15 项纯函数测试通过（共 183），固件构建/烧录成功。

## 环境和进程

- 2026-12-23 准备实施前通过 `list_agents` 检查：只有 lead 运行，其余 subagent 均
  inactive；工作区在上一批全部改动提交推送后只剩 `.idea/git_toolbox_prj.xml` 未跟踪。
- 设备当前 `rows` 为
  `antigravity:7d@3m,antigravity:3p-7d@3m,chatgpt:7d@3m,deepseek+openrouter@50s`；
  `cli_server` 已由用户配置为 `http://192.168.50.212:48702`（`cli_server_configured=true`），
  所以按 `*` 会进入实际测试流程。2026-12-23 18:12 用户报告“不通”并更正端口为 48702；
  设备 `list` 已显示 48702、WiFi 已连接（192.168.50.109）；从 Linux 直连
  `http://192.168.50.212:48702/health`（绕过本机代理）返回 200，服务为
  `quota-cli-server`，targets 为 chatgpt/antigravity-gemini/antigravity-3p。
  尚未从设备侧取得 OLED 上的具体失败文案，待用户重试并反馈。
- 开机自启动核实结果：Windows CLI 服务器首次运行写
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run\QuotaCliServer`，当前用户登录
  后启动（不是 Windows 服务）；设备上电会先抓取，7d 自动开始只在抓取后判断需要
  初始化时触发。该功能已有代码和 Linux 测试，Windows 实机自启动未验证。

## 实现与验证结果（2026-12-23）

- 新增 `firmware/src/ui_text.h`：与 UI 一致的 6/12px UTF-8 文本宽度、按像素贪心
  换行（支持 `\n`/`\r\n`），无 Arduino 依赖。
- 新增 `firmware/src/host_test.h`：测试结果分页模型；第 0 页总览，失败目标按 3 行/
  页追加原因页，最多 32 页。`main.cpp` 改用 `ui_text` 做文本宽度/解析。
- `main.cpp`：
  - `HostTestMode`/`hostTestResults` 等状态；`startHostTest()` 收集当前 rows 的
    三个 7d 目标（按 rows 顺序去重），逐个调用现有 `postCliServer()` 实际发
    `/warmup`；不写 `autoStartRuntime`。
  - `drawHostTestScreen()`：测试中显示 `刷新主机测试 i/n` 与各目标状态；结束显示
    `测试结果` + 目标成功/失败 + 页码；失败原因页标题 `<目标> 失败原因`，正文按
    128px 换行、每页 3 行。
  - `updateKeys()`：K4 `*` 启动/退出，K1 上/K2 下在结果页翻页（边界不循环），K3 `#`
    保持刷新并在结果页先退出测试；测试期间 `loop()` 暂停正常抓取与周期重画，
    `loadingAnimationTask()` 跳过测试页。
  - 无 `cli_server` → `未配置刷新主机`；无 7d 目标 → `没有7d目标`。
- 测试：`test_host_test` 新增 15 项（文本宽度、ASCII/UTF-8 换行、非法/截断 UTF-8、
  换行符、分页模型、7d 目标选择/去重/排除/容量、失败详情换行规范化）；
  `PLATFORMIO_CORE_DIR="$PWD/.pio-core" .venv/bin/pio test -d firmware -e protocol_native`
  183/183 通过。固件构建成功（RAM 13.1%，Flash 83.3%）并烧录到 `/dev/ttyACM0`。
  `ui_glyphs.h` 已由 prebuild 脚本自动加入新中文字形和 5 个全角标点字形。
- 文档：根 README 的日常操作、`firmware/README.md` 的按键映射和自动开始章节已补充
  `*` 手动测试与 K1/K2 翻页说明。
- 真机验证：尚未由主 agent 实际按 `*` 触发（等待用户测试）；设备 `cli_server` 已配置，
  按 `*` 会实际进入测试流程。没有新增 host 像素渲染场景，测试页的绘制依赖真机确认。
- 代码审查：第 1～3 轮已完成；第 3 轮无严重问题。任务记录中保留了第 3 轮的两项非阻塞边界建议。

## 第 1 轮审查记录（2026-12-23，DeepSeek 同系列）

- 结论：无严重问题。确认目标选择/去重、实际调用 `postCliServer()`、不写自动开始
  状态、测试期间暂停循环/动画、按键盘语义、分页模型和文档主体一致。
- 意见与处置：
  1. 测试前未确保 WiFi 连接，可能把本地 WiFi 问题误报成主机失败。已加入
     `settings.wifiSsid` 检查、`connectWiFi()` 和 `WiFi 未连接` 结果页；progress 页
     在连接期间显示当前目标。
  2. 串口在测试期间改配置会继续旧目标，且沿用“自动开始请求取消”文案。已记录
     `configGeneration`，连接后和每个目标返回后检查；变化即中止并显示
     `配置已变更，测试中止`。连接期间变化也覆盖。
  3. `ui_text` 对残缺/4 字节 UTF-8 缺少边界保护。已重写 `nextCodepoint()`，校验
     NUL/续字节/2/3 字节过短/代理区/4 字节上限；非法/截断字符按 U+FFFD 计宽，
     不会越过字符串 NUL；新增非法、截断、4 字节测试。
  4. 目标选择和按键/模式路径缺自动化。已抽出 `auto_start_targets.h` 的
     `collectAutoStartTargets()` 并加 3 项测试；增加 `static_assert` 约束
     `host_test::kMaxTargets` 与 `kAutoStartTargetCount` 一致且为 3。按键/模式、
     `startHostTest` 接线、loop/loading 暂停和页面绘制仍由真机验收。
  5. 测试阻塞期间按住的 K1/K2/# 可能在结果页出现时立即触发。新增
     `syncKeyBaselines()`，进入结果页前把 raw/stable 对齐当前按键电平，必须松开再按。
  6. 文档未说明测试/结果页会暂停正常刷新。根 README、firmware README 已补；本记录
     的设备状态和审查状态已同步。
- 未关闭的验证缺口：实际按 `*` 的按键路径、三个真实 `/warmup` 结果、K1/K2 翻页、
  结果页像素和 `#` 退出刷新仍需要在设备上确认；没有新增 host 像素渲染场景。
- 第 1 轮报告对应修复前的代码；上述修复已完成 181 项测试、构建与烧录，第 2 轮将
  覆盖修复后的最终代码。

## 第 2 轮审查记录（2026-12-23，DeepSeek + ChatGPT Astra）

- 第 2 轮模型：`review-hosttest-2-deepseek`（DeepSeek 同系列）和
  `review-hosttest-2-astra`（ChatGPT Astra；端点仍无 reasoning effort，使用默认 effort）。
- 结论：DeepSeek 无严重问题；Astra 指出 1 个严重问题，均为修复前代码。
- 严重问题（Astra）：跨来源串口配置变更（例如测试 ChatGPT 时完成 Antigravity login）
  虽递增 `configGeneration`，但 `postCliServer()` 等待循环只检查该目标自己的
  reset/cancel 序号，当前请求仍会等到响应或 210 秒超时。已修复：
  - `postCliServer()` 增加仅手动测试使用的 `manualTest`/`expectedGeneration`；
    开始、连接后发送前、每个等待轮次的 `processSerial()` 后都检查代次，变化立即
    `client.stop()`；
  - `startHostTest()` 每个目标开始前也 `processSerial()` 并检查代次；自动开始路径
    保持默认行为不变。
- 其他处置：
  1. WiFi 失败具体原因丢弃：已保存 `connectWiFi()` 产生的 `lastErrorDetail` 到
     结果页消息，按 3 行换行显示；通用文案仅作为兜底。
  2. 串口命令在目标间/发送前未及时处理：已在每目标开始和 `postCliServer()` 开始、
     发送前加 `processSerial()` + 代次检查。
  3. 全角标点缺字形：扩展 `sync_ui_glyphs.py` 收集 U+FF08/FF09/FF0C/FF1A/FF1B 等
     常用全角标点并重新生成 158 个界面字形；`drawUiText()` 对缺失非 ASCII 字形
     显示可见 `?`。
  4. 测试污染 `uiState`/`lastErrorDetail`：连接前保存、连接成功/失败（代次未变）
     后恢复；连接失败的具体原因先另存再显示。
  5. 去重测试分支没覆盖：测试数据改为重复 Gemini 在前，并加 `max=0`；新增
     `normalizeDetail()` 把失败详情的 CR/LF 转成空格，避免连续空行耗尽 32 页上限。
  6. README 暂停列表补上 loading 动画。
- 未关闭的验证缺口（真机）：按键/OLED 页面、真实 `/warmup`、K1/K2 翻页、WiFi 重连、
  请求等待中跨来源配置变更、长按按键和退出重测仍需用户在设备/Windows 主机验证；
  结果页是快照，测试完成后串口再改配置不会主动清除当前结果页。
- 第 2 轮报告对应修复前代码；上述修复已完成 183 项测试、构建与烧录，第 3 轮将
  复核最终代码。

## 第 3 轮复核记录（2026-12-23，DeepSeek + ChatGPT Astra）

- 模型同第 2 轮；复核最终修复后的代码，未发现严重问题。第 2 轮 Astra 的跨来源
  配置变更 210 秒阻塞问题已确认修复；自动开始调用仍为 `manualTest=false`，行为
  未变。WiFi 状态恢复、去重测试、详情换行归一化、全角标点字形、缺失字形占位均
  已确认。
- 第 3 轮仍有两项非阻塞边界建议（本轮未改，留作后续）：
  1. 手动测试的 `postCliServer()` 在 DNS/TCP 同步阻塞调用提前失败后，返回前没有
     再处理一次串口；`startHostTest()` 每个目标返回后已检查代次，但若命令恰在最后
     一次串口消费后到达，结果页仍可能先出现。同理可在 'client.print()' 前再消费一次。
  2. 失败详情只含空格/换行时，`normalizeDetail()` 归一后不是 `isEmpty()`，可能显示
     空白原因页；应再做一次 trim 兜底。
- 自动化仍是主机侧：183 项测试通过，`sync_ui_glyphs.py --check` 158 字形，固件
  构建 RAM 13.1%/Flash 83.3%。实体按键/OLED、真实 `/warmup`、K1/K2 翻页、WiFi
  重连、请求等待期间跨来源改配置、长按按键和退出重测仍需用户在真机确认。
- 本轮报告后主 agent 只执行了最终固件烧录，没有再修改代码。

### 2026-12-23 18:16（UTC+8）刷新主机实测

- 用户要求“做刷新，看看”，主 agent 从本机绕过代理直接向
  `http://192.168.50.212:48702/warmup` 依次 POST 了三个真实目标：
  - `chatgpt`：HTTP 200，`{"ok":false,"error":"codex warmup failed (exit 1)"}`（约 20 秒）
  - `antigravity-gemini`：HTTP 200，`{"ok":false,"error":"warmup failed"}`（立即返回）
  - `antigravity-3p`：HTTP 200，`{"ok":false,"error":"warmup failed"}`（立即返回）
- 结论：端口、主机和局域网可达性正常；设备 `cli_server` 已是 48702、WiFi 已连接
  （192.168.50.109）。失败发生在刷新主机执行 Windows 本机 Codex/agy CLI 的阶段，
  不是设备到主机的网络或端口问题；设备手动测试页会显示上述服务端返回的错误。
- 服务端公开错误不包含内部细节，需要看 Windows 日志：
  `%LOCALAPPDATA%\QuotaCliServer\logs\server.log`（托盘菜单“打开日志”）。重点看
  `target=chatgpt`、`target=antigravity-gemini`、`target=antigravity-3p` 的 error。
  antigravity 两条的 HTTP 文案是通用 `warmup failed`，通常对应 buildPlan/配置/
  `agy` 路径/模型选择等内部错误；chatgpt 是 Codex CLI 退出码 1。
- 待用户侧检查：运行托盘的 Windows 用户是否已登录 Codex 与 agy（且与设备账号
  一致；设备 Antigravity 账号为 `xiaolingxinna@gmail.com`）、`codex`/`agy` 是否在
  该用户/该进程 PATH 中、`%APPDATA%\QuotaCliServer\config.json` 的 `codex.path`/
  `antigravity.path`/模型字段是否正确。

## 2026-12-24 错误回传增强（进行中）

- 用户确认 Windows 刷新链路已修好，要求“把错误回传做好一点”；此前已明确如果单片机
  显示不下就优化分页。
- 现状：`/warmup` 的 `error` 对已知失败只含公开类别，其他内部错误统一
  `warmup failed`；Codex/agy 的子进程 stderr 被丢弃、stdout 只在引擎内部使用，导致
  设备只能看到“失败”而看不到原因。
- 本轮目标：
  1. 服务器保留短 `error` 类别，新增脱敏、限长的 `detail` 诊断字段；将内部错误详情
     和 Codex/agy 的 stdout/stderr 摘要（带标签、去掉控制字符/ANSI、按现有规则脱敏）
     放进 `detail`。
  2. 设备解析并优先显示 `detail`，失败原因页继续按 3 行分页；扩大错误缓冲和页数上限，
     用真实长错误验证页数。
  3. 保持 `/health`、成功响应、来源限制和既有短错误字段兼容；完整输出不得含凭据。
- 验收依据（基线：当前未提交工作区，HEAD `179c157`）：
  - 服务器单元测试：内部错误 detail 含实际原因；子进程 stderr/stdout 出现在 detail
    且 token 被脱敏；公开 `error` 仍为短类别；成功响应无 detail；详情长度受限。
  - 设备单元测试：解析 detail 并回退 error；长详情多页、总页数在扩大后的上限内；
    原有 183 项测试不回归（最终共 187 项）。
  - 构建：Go 测试/交叉编译 Windows exe；固件测试、构建、烧录。
  - 真机：Windows tray 服务器换成新 exe 后，设备按 `*` 能看到更完整原因；OLED 实际
    字体对非 ASCII 动态字符仍可能显示 `?` 占位。
- 设计取舍：这是对既有“公开错误不包含系统路径/子进程输出”规则的修改；detail 仅
  在局域网接口返回，仍做脱敏和长度限制，不改变来源限制。Windows 服务器需要用户
  替换 exe 并重启后才能体现在真机上。

### 2026-12-24 错误回传实现与验证

- 服务器 `internal/server`：
  - `statusResponse` 增加 `detail`（`omitempty`）；`/warmup` 失败时 `error` 仍为短类别，
    `detail` 返回 `logging.Sanitize` 后的详细原因（最多 500 个 Unicode 字符）。
  - 普通内部错误以前只回 `warmup failed`，现在 detail 返回实际内部错误文本；`Failure`
    的公开 category 保持不变，detail 返回其内部明细。
- 服务器 `internal/warmup`：
  - `procResult` 增加 `StdoutTail`/`Stderr`；stdout 前缀仍按 512 KiB 捕获供 `agy models`
    解析，stdout 尾部另用 16 KiB 尾缓冲，stderr 用 16 KiB 尾缓冲。
  - 失败时把脱敏、限长的 stdout/stderr **真正的尾部**摘要附加到 `Failure` 内部 detail；
    两路输出合计最多 300 个 Unicode 字符（含 `stderr:`/`stdout:` 标签），开始失败、
    超时、退出码、`agy models` 失败等路径都覆盖。
  - `logging.Sanitize` 先移除 ANSI CSI/OSC 和控制字符，再做凭据形状脱敏，避免
    `sk-<ANSI>...`、`Bearer <ANSI>...` 这类切割绕过；继续折叠空白并限长。
- 设备 `firmware`：
  - `cli_server::parseWarmupResponse` 新增 detail 参数/重载，设备优先显示 detail，无
    detail 时回退 error；旧调用兼容。
  - `postCliServer` 用静态 2048 字节 detail 缓冲（避免与 loop/startHostTest 栈帧叠加）；
    测试失败详情直接对 String 原地规范化并 trim，不再分配第二份 2048 字节栈缓冲；
    `host_test::kMaxPages` 从 32 提高到 64，失败原因仍每页 3 行、每行 128px；
    `drawUiTextLine` 行缓冲从 40 提到 48 字节，容纳 10 个 4 字节 UTF-8 字符。
  - 固件静态帧复核：`postCliServer` 2544→480 B，`loop`（含内联 startHostTest）
    624 B，`handleSerialCommand` 1600 B，`drawScreen` 464 B；最坏串口配置命令路径
    从约 7.5 KiB 降到约 3.2 KiB（不含更深库调用）。
- 测试结果（本轮代码状态）：
  - `go test ./...`：6 个包全部通过；`GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...`
    无输出；Windows 交叉编译成功，产物 `cli-server/dist/quota-cli-server.exe`（11,218,944 字节）。
  - 固件 `protocol_native`：187/187 通过（新增 detail 解析/截断、4 字节 UTF-8 行、
    原地归一化、3 个 500 字长失败原因共 52 页测试）；固件构建成功，RAM 13.8%，Flash 83.3%。
  - 新增服务器测试：内部错误 detail、真实尾部（stderr>16 KiB）、stdout/stderr 双流
    尾部、token 脱敏（含 ANSI 切割）、公开 error 保持短类别、成功响应无 detail、
    detail 总长≤500；`logging.Sanitize` ANSI/OSC/控制字符和切割 token 测试。
  - Windows exe 与固件已重新构建；尚未替换到 Windows 主机，设备固件尚未重新烧录。
- `alint config inspect firmware/src/cli_server.h cli-server/internal/server/server.go`：
  `rules:` 为空，本仓库无适用 alint 规则，跳过 `alint --dirty`。
- 未完成：第 2 轮代码审查、固件重新烧录、Windows 服务器替换新 exe 后真机验证；
  当前 Windows 主机仍运行旧 exe（新 detail 尚未生效），设备仍为旧固件。

## 第 1 轮审查记录（错误回传，2026-12-24，DeepSeek 同系列）

- 结论：2 个严重问题，均已在代码中修复。
  1. **脱敏顺序可被 ANSI/控制字符切割绕过**：原实现先 `Redact` 再清 ANSI；已改为先移除
     ANSI CSI/OSC 和控制字符，再脱敏；新增 `sk-\x1b…`、`Bearer \x1b…`、NUL 切割和
     OSC 测试；HTTP/Engine 路径均有回归测试。
  2. **固件栈高水位风险**：两处 2048 字节栈缓冲叠加，最坏串口配置命令路径约 7.5 KiB，
     loop 任务栈 8192 B。已把 `postCliServer` 的 detail 缓冲改为静态、`startHostTest`
     去掉第二份缓冲并原地规范化；静态帧降到约 3.2 KiB。未在真机测
     `uxTaskGetStackHighWaterMark`，仍列为验证缺口。
- 改进建议处置：
  - 输出前缀不是真正尾部：已增加 stdout/stderr 尾缓冲（stdout 另保留前缀供 `agy models`
    解析），补 >16 KiB 输出和双流尾部测试。
  - 每路 300 rune 与总 500 冲突：已改为两路输出合计 300 rune（含标签），detail 严格
    ≤500，文档/测试同步。
  - `Sanitize` 截断实际可达 503、文档写 500：`errorFields` 改为严格 300/500 口径，
    详情截断包含省略号在 500 内。
  - 空公开错误无兜底：已补回退到 `warmup failed`。
  - 4 字节 UTF-8 单行 40 字节溢出 40 字节行缓冲：已把 `drawUiTextLine` 缓冲调到 48 B，
    补 10 个 4 字节字符一行的测试。
- 保留的已知边界：动态 CLI 文本中未收录的非 ASCII 字形只能显示 `?`；Windows 实机
  detail、OLED 显示和栈水位待验证。`alint` 仍无规则。

## 第 2 轮审查记录（错误回传，2026-12-24，DeepSeek + ChatGPT Astra）

- 两个系列均指出同一严重问题的未关闭部分：`Sanitize()` 先把换行/制表符变成空格再
  脱敏，`sk-
<body>`、`sk- <body>`、`Bearer abc
<body>`、敏感键值跨行等空白切分
  仍可泄漏 token 主体；该问题在 HTTP detail 和日志两条路径都可复现。
- 修复：`logging.Sanitize` 先清理 ANSI/OSC/控制字符，再在“去掉所有空白”的副本上跑
  凭据触发模式（Authorization/Bearer/sk-/JWT/Google/GitHub/API-key/password 等，
  含空白切分和跨行），把命中的起始位置映射回原文并从该位置到末尾整体替换为
  `<redacted>`。非敏感文本不受影响；`authorization required` 这类无凭据内容的普通
  文字有回归测试。这个策略会牺牲敏感标记之后的上下文，但确实保证后续 token 片段
  不落入 detail/日志。
- 其他第 2 轮建议处置：
  - 两路输出摘要实际 302 字符：已把分隔符 `"; "` 计入 300 字符总预算，并补
    `processOutput()` 直接长度断言。
  - 尾缓冲截断可能从 token 中间开始：`tailBuffer` 记录 `truncated`；截断后的
    stdout/stderr 摘要会丢弃首个不完整物理行，再脱敏。
  - `Failure` 注释仍声称只有 PublicMessage 可返回 HTTP：已改为短 error 类别与
    脱敏/限长后的 detail 诊断，明确两者都不是凭据安全容器。
  - 补充 `sk-\n`、`sk-\t`、`sk-\r\n`、`sk- `、`Bearer abc\n<...>`、键值跨行、
    `sanitize` 普通文案、Engine/HTTP 路径的测试。
- 第 2 轮后复核结果（修复后）：`go test ./...` 全部通过；`GOOS=windows go vet` 无
  输出；固件 187/187 通过，RAM 13.8%、Flash 83.3%；Windows exe 11,218,944 字节。
  本机 `go test -race` 因环境没有 clang、CGO_ENABLED=0 无法运行（不是代码失败）。
- 仍未完成：第 3 轮复核、固件重新烧录、Windows 主机换新 exe 后的真机验证；静态帧
  已降到约 3.2 KiB，但未测真机栈水位。

## 第 3 轮审查记录（错误回传，2026-12-24，DeepSeek + ChatGPT Astra）

- 审查意见：
  - Astra：带命名空间前缀的敏感键（`OPENAI_API_KEY`、`GITHUB_TOKEN`）因前导下划线
    被词边界规则跳过；贪婪非重叠匹配会先吞掉词内伪候选（如 `task-`），导致后续真实
    凭据被漏检。
  - DeepSeek：先删除 ANSI/控制字符再做词边界检查，会把 `foo<ESC>sk-...` 误判为
    单词内部，形成新的脱敏回归；另外截断首行对所有截断无条件丢弃，可能丢掉完整
    首行或单行错误。
- 修复：
  - `stripEscapesAndControls` 把 ANSI/OSC 和控制字符替换为空格，保留边界；实际合并
    空白由后续检测完成。
  - 触发模式拆分为 `credentialTrigger`：键名（含命名空间前缀、`token`/`secret`/
    `password` 等）不做词边界限制；Bearer/sk/JWT/Google/GitHub 仍做边界限制。
  - 搜索改为遇到被边界检查拒绝的候选后从下一个字符继续，避免贪心匹配吞掉后续；
    新增 `task-...` 后接真实 token、命名空间键、ANSI 边界回归测试。
  - `tailBuffer` 增加 `midLine`；截断点落在一行中间时才丢弃不完整首行；若保留
    文本中仍有凭据标记，整个流摘要不返回。新增跨行敏感上下文测试。
  - `PublicMessage()` 注释和 `processOutput()`/截断处理注释已修正。
  - 对 `authorization: required` 一类标签式普通文字采取保守截断，新增测试并在
    README 说明这一取舍。
- 验证（最终代码）：Go 全部包测试通过；`.tools/go/bin/go test -race` 通过；
  `GOOS=windows` vet 无输出；固件 187/187 通过、RAM 13.8%、Flash 83.3%；
  Windows exe 11,218,944 字节。尚未进行第 4 轮复核、设备烧录和 Windows 实机部署。

## 第 4 轮审查记录（错误回传，2026-12-24，DeepSeek + ChatGPT Astra）

- 两系列指出带引号/命名空间的 Authorization 仍可漏脱敏：`authorization[:=]` 要求
  词边界且不接受字段名后的引号；`HTTP_AUTHORIZATION` 前有下划线，`"Authorization":`
  在字段名与冒号之间有引号。Basic 主体被空白切分时只剩第一段被 `reAuthHeader`
  遮盖。另有无边界键名误伤 `max_token`/`my_secret`、截断摘要整段丢弃等非阻塞取舍。
- 修复：Authorization 触发改为无边界、允许可选尾引号
  `(?i)authorization["']?[:=]`；新增命名空间/带引号 Authorization + Basic 跨行测试，
  覆盖日志、Engine 和 HTTP 三层。`Sanitize` 现在能覆盖 `HTTP_AUTHORIZATION`、
  `Proxy-Authorization` 等包含 Authorization 的字段名。
- 保留的取舍：无边界键名会保守遮盖 `max_token=100`/`my_secret` 等普通标识符；截断流
  中检测到凭据标记时整段摘要不返回；ANSI/控制字符替换为空格可能改变普通词内文本。
  这些已在 README/本记录说明，属于安全优先策略，不是阻塞缺陷。
- 验证：Go 全包测试、`.tools/go/bin/go test -race`、Windows vet 均通过；固件
  187/187、RAM 13.8%、Flash 83.3%；Windows exe 11,218,944 字节。尚未做第 5 轮
  针对性复核、设备烧录和 Windows 实机部署。

## 第 5 轮针对性复核（2026-12-24，DeepSeek + ChatGPT Astra）

- 复核对象：第 4 轮 Authorization 严重问题的修复及上下游。
- 结论：两个系列均回复“可以交付”，无严重问题。确认 `HTTP_AUTHORIZATION:`、
  `"Authorization":`、`Proxy-Authorization:` 及 Basic/raw 值跨行/空白切分场景会从
  Authorization 字段起整体替换为 `<redacted>`；日志、Engine、HTTP 三层测试通过。
- 已知非阻塞取舍（未改变，已在 README 记录）：无边界键名会保守遮蔽普通标识符、
  截断流出现敏感标记时整段摘要不返回、ANSI/控制字符替换为空格可能改变普通词内文本。
- 最终状态：设备固件已烧录并联网（WiFi 192.168.50.109，`cli_server`
  `http://192.168.50.212:48702`）；Windows exe 已编译为
  `cli-server/dist/quota-cli-server.exe`（11,218,944 字节），运行中的 Windows 主机
  仍需用户替换/重启后生效。未修改 Windows 主机，未重新触发真实 `/warmup`。
