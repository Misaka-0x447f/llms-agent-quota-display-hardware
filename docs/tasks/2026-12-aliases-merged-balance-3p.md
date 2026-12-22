# 任务记录：Antigravity 别名、余额合并显示、3p 额度与窗口自动开始调研

## 当前阶段与下一步

- 阶段 3（实施、验证、审查）完成。实现已完成；第 1～8 轮审查及修复完成；第 8 轮的
  端点规范化/Windows mutex 严重问题及文档/测试缺口已修复。主 agent 判断可以交付；
  用户 2026-12-20 确认「进入实施」，2026-12-22 确认将当前全部未提交改动一起提交并
  推送 `origin/main`（含后续 3p/合并行视觉调整和 CLI 串口修复，不建分支/PR）。
- 最终补充决定：本轮设备直接跳过 Claude（`claude:7d` 不触发自动开始，不发请求、不显示
  失败）；托盘图标先用默认简单图标。服务器对未知/不支持的 target 返回失败。
- 下一步：用户 2026-12-22 已确认当前全部未提交改动一起提交、推送 `origin/main`。
  Windows 实机、设备端到端、真实上游响应和第 8 轮后未再启动的第 9 轮审查仍作为
  明确限制披露。
- 2026-12-22 后续调整（用户确认真实 Antigravity 登录成功后）：3p 徽标字母由 `G`
  改为 `C`，随后按用户要求改成无外框的白色 C（不再半反色），见
  [2026-12-3p-badge-c](2026-12-3p-badge-c.md)；
  合并余额行两侧改为左右贴边、中间 space-between，见
  [2026-12-merged-row-space-between](2026-12-merged-row-space-between.md)。
- 已确认设计原型：`docs/prototypes/2026-12-3p-badge-and-merged-balance.html`
  （128×64、3 倍放大；预览截图 `.shots/2026-12-prototype.png`，本地临时目录，不提交）。
  本地 Windows exe 是构建产物（`cli-server/dist/`，不提交）。
- 用户 2026-12-20 一次提出四项，消息原文：

  1. 为 antigravity 新增别名：gemini、agy。
  2. 调研一下能否做自动刷新，现在很多模型提供商都是额度倒计时不会自动开始，除非用户侧发出模型请求。
  3. 新增一种配置，合并 deepseek 和 openrouter 的金额显示，预期效果：`ds  123.45 or  45.67`，这种方式不兼容单提供商多个帐号。
  4. 会需要你新增一种配置，读取 agy 的 claude/gpt 类额度，前缀同样是 G，但上半边反色下半边正常。

## 阶段 3 实施进度（2026-12-20）

- 固件已完成（等待审查/真机）：
  - `row_config.h`：`gemini`/`agy` 别名、`antigravity:3p-7d`/`3p-5h`、合并行
    `deepseek+openrouter`、多 key 冲突纯函数、3p 窗口工具函数。
  - `antigravity_protocol.h`：一次解析 Gemini/3p 三个窗口，1970→未知、disabled→
    占位、解析层坏桶 per-window invalid；`fetchAntigravityQuota` 按已配置窗口在两
    主机间选最佳快照。抓取层策略：任一已配置窗口损坏 -> 整源 kBadData（保留旧值）；
    只配置了 7d（没有配置 3p-5h）、这些 7d 缺失且其他未配置桶可用时，只有配置了
    CLI 服务器才接受快照并触发自动开始。
  - `window_render.h`：半反色 G 绘制；`balance_render.h`：合并余额行共享渲染。
  - `auto_start.h`：7d 窗口滚动/缺失/过期判断；`cli_server.h`：URL 与 `/warmup`
    响应纯解析；`main.cpp`：`cli_server` 配置、自动开始触发/失败状态/状态字段、
    3p 数据与徽标、合并行绘制与多 key 校验。
  - `row_view.h`：新增状态词「自动触发倒计时失败」；`ui_glyphs.h` 已同步。
  - 验证：`PLATFORMIO_CORE_DIR="$PWD/.pio-core" .venv/bin/pio test -d firmware
    -e protocol_native` → 124 个用例全部通过（第 1 轮修复时；第 2 轮修复后 133；
    第 3 轮修复后 138；第 4 轮修复后 140；第 5 轮修复后 146；第 6 轮修复后 152；
    第 7/8 轮修复后 154）；固件构建成功（RAM 13.0%，Flash 82.9%）；
    `sync_ui_glyphs.py --check` 通过（134 个字形）。
  - 电脑端渲染：`render_rows_host.cpp` 已扩展到 20 个场景（含 3p 半反色徽标、
    未开始/disabled、四行混排、合并行正常/陈旧/缺失/长金额）。人工检查了
    12～20 号帧：半反色 G 上半白底黑字/下半黑底白字，合并行 `ds  123.45 or  45.67`
    按预期缩放，缺失/陈旧标记正确。截图临时保存在 `.shots/`（不提交）。
  - 注意：本环境没有 PATH 里的 `pio`，在 `.venv/`（已 gitignore）用 uv 安装了
    PlatformIO；`.tools/`（已 gitignore）里放了 Go 1.25.5 用于交叉编译。
- Node CLI 已完成：别名、3p 窗口、合并行、多 key 同请求冲突、`--cli-server`、
  provider 别名、帮助与测试；`pnpm --dir cli check` 49 个用例全部通过（需关掉
  pnpm 的只读 store 管理/依赖校验）。主 agent 额外把 CLI 的 IPv6 URL 拒绝与固件
  对齐。
- Windows CLI 服务器已完成（`cli-server/`，Go 1.25）：
  - 自安装到 `%LOCALAPPDATA%\Programs\QuotaCliServer\`、HKCU Run 登录启动、
    单实例、托盘（左键无动作，右键复制地址/打开配置文件夹/打开日志/退出）、
    默认端口 8787、可选 `%APPDATA%\QuotaCliServer\config.json`、日志轮转与脱敏；
    异常时才弹错误消息框（正常只有托盘）。
  - `POST /warmup` 只接受 `chatgpt` / `antigravity-gemini` / `antigravity-3p` 与
    `window=7d`；`claude` 返回 200+ok:false 不执行；未知 target/坏 JSON 400；响应带
    明确 `Content-Length` 和 `Connection: close`、无 chunked；HTTP 超时为命令超时
    +30s。来源限制为私有/回环/链路本地/CGNAT。
  - 内置 Codex CLI（按 model cache 选最轻模型）与 agy CLI（`agy models` TSV 选
    各池最轻模型）；`.cmd`/`.bat` shim 走转义后的 `cmd.exe`；Windows Job Object
    回收进程树。服务器不读登录凭据、不记录请求体/成功输出、日志做模式脱敏。
  - 验证：`go test ./...`、`go test -race ./...`、`go vet ./...`（Linux 与 Windows
    目标）全部通过；Linux 假 CLI 端到端验证 `/health`、`/warmup` 成功/claude/
    坏 JSON；Windows 交叉编译产物 `cli-server/dist/quota-cli-server.exe`
    （9,905,664 字节，PE32+ GUI x86-64）。`dist/` 和 `.tools/` 已加入 `.gitignore`，
    不提交二进制。
  - 已知限制/未验证：托盘/自安装/开机启动/剪贴板/防火墙/真实 Codex 与 agy 参数仍需
    Windows 实机验证；`claude` 不支持；来源限制没有配置开关；`command_timeout_seconds`
    大于 180 秒时设备会先超时但服务器会继续执行；多 Windows 用户会话会争用 8787。
- alint：分别对 `firmware/src/main.cpp`、`cli/src/cli.ts`、
  `cli-server/internal/server/server.go`、`README.md` 和原型 HTML 执行
  `alint config inspect`，`rules:` 均为空；按规则视为仓库没有 alint 规则并跳过
  `alint --dirty`（此前试跑过一次，无输出，不作为审查证据；生成的 `.alintcache`
  已删除）。后续各轮沿用本结论。
- 已知未验证：真机（屏幕/串口/自动开始链路）、Windows 托盘/自安装/开机启动/
  真实 Codex 与 agy CLI、Windows 防火墙。需要用户 Windows 实机验收。
- 已知交互限制：设备自动开始同步等待期间主循环阻塞，CLI 的 `update`/`login`/
  `list` 默认 20 秒超时可能先报错；请求可能已送达设备，设备仍可能继续执行配置修改。
  同步等待是用户确认的设计，未改成异步。

## 阶段 3 审查记录（2026-12-20）

- 代码基线：HEAD `1d2967c`，本轮改动全部在工作区（含新增的 `cli-server/`、原型、
  任务记录）。审查范围：`firmware/`、`cli/`、`cli-server/` 源码与测试、README、
  `firmware/README.md`、原型、任务记录；排除 `.tools/`、`.venv/`、`.shots/`、
  `.pio*`、`cli-server/dist/`、`.idea/git_toolbox_prj.xml`、`cli/pnpm-workspace.yaml`。
- alint：对 C++、TypeScript、Go、README、HTML 各取代表文件执行
  `alint config inspect`，`rules:` 均为空，按规则视为仓库无 alint 规则并跳过
  `alint --dirty`（此前试跑无输出，不作为证据；`.alintcache` 已删除）。后续沿用。
- 第 1 轮（DeepSeek 系列 subagent `review-1`，只读，2026-12-20）：报告覆盖上述
  dirty 工作区；独立重跑 CLI 49、native 117、固件构建、glyph check、Go test/vet/
  Windows 交叉编译，并检查了 12～20 号渲染帧。结论无阻断，3 个重要偏差、若干建议：
  - 重要 1：`disabled` 的 7d 桶被当成 `present=false` 触发自动开始。**属实，已修**：
    `RateWindow` 增加 `disabled`，`parseBucket` 在 `disabled` 时保留该标记，
    `AutoStartObservation` 带 `disabled` 并直接判 `kActive`/清历史；补了 7d disabled
    解析测试和 auto-start 测试。
  - 重要 2：失败后的 5 分钟冷却要等下一次正常来源抓取（默认 10 分钟，最长 24 小时），
    `retry_in_seconds` 归零时并不会发请求。**属实，已修**：新增
    `quota::earlierDue()`，失败时把来源 due 提前到「正常到期与冷却结束中更早者」；
    默认窗口 10 分钟因此 5 分钟后重抓并重试。补了调度纯函数测试。
  - 重要 3：`ignoreNextRolling` 在下一次判断就清除，下一观察未滚动时会丢失防重语义。
    **属实，已修**：只在 reset 真正前进时消费 flag；未前进则保留；reset 前进但已有
    消耗时也消费（避免残留）。补了两个回归用例。
  - 建议 4：daily/prod 两份快照互补时整份选择、不逐窗口合并。**记录为已知限制**，
    未改代码；README 已注明，需真实账号确认互补响应是否出现。
  - 建议 5：CLI/固件 URL 口径不一致（多个末尾 `/`、主机名长度、scheme 大小写）。
    **属实，已修**：固件只允许一个末尾 `/`、scheme 大小写不敏感、主机名 ≤63；CLI
    增加主机名 ≤63；两侧测试同步。CLI 仍会把大写 scheme/域名规范化为小写。
  - 建议 6：自动开始失败会盖住之后出现的来源错误。**用户 2026-12-21 决定来源错误
    优先**；已修：`drawRow` 和 `syncOverallState` 先看来源状态，来源正常时才显示
    自动开始失败；新增 `quota::showAutoStartFailure()` 纯函数及测试。`status.auto_start`
    仍保留失败详情。
  - 建议 7：设备只等连接关闭/210 秒，且多目标串行累加阻塞。**部分处理**：响应循环
    增加按 `Content-Length` 提前结束（服务器明确带 Content-Length，不再依赖对端关闭）；
    多目标串行等待已写入 README（每目标最长约 210 秒，依次累加）。同步等待本身
    是用户已确认的设计，未改成异步/并发。
  - 建议 8：失败文案实际 9 个汉字/108px，测试和原型按 10 个/120px。**属实，已修**：
    测试改用 9×12=108，补了短过期时间仍可显示的用例；原型注释改为 9 个/108px。
  - 建议 9：原型仍写 `claude:7d` 会触发并显示失败，与最终决定不一致。**属实，已修**：
    两个原型都改为设备直接跳过、不发请求、不显示失败，服务器收到才返回 ok:false；
    自动开始标题从“待确认”改为“已确认”。
  - 建议 10：`cli-server` 中 `IsKnownTarget`、`limitedBuffer.truncated` 死代码。
    **属实，已修**。
  - 建议 11：审查产生的 `.alintcache` 未忽略。**已删除**；alint 已按无规则跳过。
- 第 1 轮修复后的验证：native 124 通过、CLI 49 通过、Go
  `test`/`vet`/Windows cross-build 通过、固件构建成功（RAM 13.0%，Flash 82.7%）、
  glyph check 通过、电脑端 20 帧渲染重新生成成功。审查后重跑了 Go `test -race`
  与 `go vet`（Linux + Windows）。
- 第 2 轮（2026-12-21，主模型 `subagent` + 用户提供的 `subagent_codex`）：同一
  快照 `HEAD=1d2967c8...`、`git diff HEAD` SHA-256 `dee2625d...`、未跟踪范围
  SHA-256 `49c042f8...`。Codex 报告 3 个严重问题 + 4 条建议；DeepSeek 报告 1 个
  严重问题 + 8 条建议。Codex 还按「原始内容拼接」得到未跟踪摘要 `5ac6b1...`，
  与本次 `sha256sum` 组合口径不同；DeepSeek 用相同口径复核 `49c042f8...`，HEAD 与
  工作树一致，判断为摘要口径差异，不是文件变化。报告均对应修复前代码，以下是主
  agent 的处置：
  - Codex 严重 1（失败后下一次同 reset 抓取会清掉失败/重试；冷却从 POST 开始算；
    短间隔/耗时失败丢重试期限）：**属实，已修**。`AutoStartRuntime` 增加
    `failedForRolling`/`failedResetAt`；新增 `autoStartRollingStillPending()`；
    冷却改为 POST 结束后起算；冷却期间及失败后把来源 due 重新压到冷却结束；失败
    清掉 `ignoreNextRolling`；新增 pending 测试与 reason 测试。
  - Codex 严重 2（只监视一个缺失的 7d 窗口时源级 `usable=0` 导致 `kBadData`，到不了
    自动开始）：**属实，已修**。新增 `missingMonitoredSevenDay()` 与
    `acceptAntigravitySnapshot()`；只配置且被监视的 7d 缺失、其他未配置桶可用时，
    只有配置了 CLI 服务器才接受快照并触发；第 3 轮进一步收紧为没有配置 3p-5h
    才启用该回退。未配置服务器/坏桶/disabled 语义保持。
    补了 7d 缺失与接受策略测试。
  - Codex 严重 3（HTTP 正文截断仍可能把完整 JSON 判成功；Content-Length 扫描可误匹配）：
    **属实，已修**。`cli_server.h` 增加严格响应头解析（按行匹配 Content-Length、
    只接受十进制 0..4096、重复值冲突拒绝），设备按声明的正文长度校验后才解析 JSON；
    不再依赖连接关闭或逐字节扫头。补了完整/截断/缺头/坏值/重复头/X-Content-Length
    测试。
  - DeepSeek 严重 1（`ignoreNextRolling` 在 expired/unknown/missing 分支被提前清掉）：
    **属实，已修**。flag 只在 reset 真正前进或从 missing/unknown 第一次出现 reset
    时消费；missing 分支保留 flag；失败清 flag；补了 expired/unknown/missing 回归
    用例。
  - Codex 其它建议：原始 URL 校验（6 位端口、反斜杠）**已修**；换账号按来源重置
    **已修**（`resetAutoStartForSource`）；显式空字符串/`null` window **已修**
    （`json.RawMessage`）；Codex 自动模型校验 **已修**；测试/文档陈旧项**已修**；
    Windows Job Object 的启动后附加竞态**保留为已知限制**（README 已写明，需
    Windows 实机验证，不在此环境做未经测试的 CreateProcess 改造）。
  - DeepSeek 其它建议：缺端口默认 80 与服务器 8787 不一致 **已修**（两端默认 8787，
    CLI 回显显式端口，显式 `:80` 保留）；日志打开/轮转失败后永久静默 **已修**
    （`nextOpenAttempt` 重试与测试）；Content-Type/Origin 的浏览器跨源风险 **已修**
    （`/warmup` 要求 `application/json`，拒绝带 `Origin`）；坏桶语义与缺失语义
    **文档已对齐**（任一已配置桶损坏仍整源失败并保留旧值）；顶层 `state` 仍是
    第一个异常行、行内来源优先 **保持并写明**；Codex 模型 ID 校验 **已修**；
    测试/文档边界、IPv6 仅 IPv4 监听等**已修**。
  - 第 2 轮修复后验证：native 133 通过、CLI 49 通过、固件构建成功（RAM 13.0%，
    Flash 82.7%）、glyph check 134、Go `test`/`race`/`vet`/Windows cross-build、
    20 帧电脑端渲染重新生成成功。Windows exe 重建为 9,891,328 字节。
  - 第 2 轮报告对应修复前代码；修复后的代码由第 3 轮继续审查。
- 第 3 轮（2026-12-21，主模型 `subagent` + `subagent_codex`）：快照 `HEAD=1d2967c8...`、
  `git diff HEAD` SHA-256 `d01abf34...`、未跟踪范围 `61b19dd4...`。Codex 报告 4 个
  严重问题 + 5 条建议；DeepSeek 报告 0 个严重问题 + 5 条建议。已核实处置：
  - Codex 严重 1（窗口缺失时自动开始失败占两屏）：**属实，已修**。新增
    `showAutoStartFailureView()`，固定 `phase == 2`；来源错误分支保持不变；补两帧
    测试。缺失窗口第一屏恢复占位，第二屏显示失败。
  - Codex 严重 2（仍 expired 的 reset 前进会提前消费成功后的抑制标志）：**属实，已修**。
    改为只有非 unknown、非 expired 的 reset 前进/首次可用 reset 才消费；补
    「expired 前进仍过期」「missing 后首次出现 expired reset」回归。
  - Codex 严重 3（声明正文内的原始 NUL 被 C 字符串截断）：**属实，已修**。
    `parseWarmupResponse` 增加带 length 的版本，正文范围内查 NUL，用
    `cJSON_ParseWithLengthOpts`；补嵌入 NUL 测试。
  - Codex 严重 4（Windows 首次日志打开失败直接退出）：**属实，已修**。新增
    `logging.OpenDeferred`，首次失败保留 `file==nil` 继续服务，`openLocked` 内含
    `MkdirAll` 供后续重试；Windows 入口改用 OpenDeferred；补首次打开失败恢复测试。
  - DeepSeek 建议 1（Antigravity 缺失回退范围大于验收）：**属实，已修**。新增
    `missingSevenDayFallback()`，要求没有配置 3p-5h；只配置了 7d 才允许缺失回退；
    补测试和文档。坏桶仍整源失败。
  - DeepSeek 建议 3（合并冲突报错不指出平台）：**已修**。设备报错追加 DeepSeek /
    OpenRouter 的 key 数量和平台名；CLI 原有提前校验保留。
  - DeepSeek 建议 4（日志轮转失败无限增长/每行重试）：**已部分修**。新增 30 秒轮转
    退避和测试，文档写明占用期间不保证严格上限；仍不做备用文件/暂停写入。
  - DeepSeek 建议 5（任务记录当前阶段/基线陈旧）：**已修**。更新当前阶段、下一步、
    原型标题、改动前基线标题、验收清单状态和 `dist/` 不提交标注。
  - DeepSeek 建议 2 / Codex「生产调度序列测试」：**未完成**。纯度较高的
    `evaluateAutoStart`/`recordAutoStartResult`/`autoStartRollingStillPending`/
    `earlierDue`/`mergeFutureCooldown` 均有测试，但 `main.cpp` 的 POST/冷却/来源 due
    调用顺序仍无原生编译覆盖；记录为测试缺口，未做较大 `planAutoStart` 重构。
  - Codex 其它建议：冷却期限穿过来源错误路径**已修**（`mergeAutoStartRetry` +
    `mergeFutureCooldown` + 测试）；HTTP 状态行/字段名/Transfer-Encoding 严格化
    **已修**；主机字符集（ASCII 字母数字 `._-`）两端对齐**已修**；`Origin` 按字段
    存在性判断**已修**；`command_timeout` 远大于设备 210 秒时的 `already running`
    重试碰撞**已补文档**；Job Object 竞态保留已知限制。
  - Codex 报告未跟踪摘要用另一种方法得到 `13f849da...`；DeepSeek 复核本次
    `61b19dd4...` 一致，HEAD 与工作区未变，判断为摘要口径差异。Codex 环境的
    Claude OAuth 回调监听被 EPERM 阻断（48/49）；主 agent 与 DeepSeek 侧 49/49。
  - 成功发送后同样保留 5 分钟发送冷却（防止服务器返回成功但窗口一时未反映时连续消耗），
    `status.auto_start[*].retry_in_seconds` 在成功后的非零不代表失败；文档已写明。
  - 第 3 轮修复后验证：native 138、CLI 49、固件构建成功（RAM 13.0%，Flash 82.8%）、
    glyph check 134、Go `test`/`race`/`vet`/Windows cross-build、20 帧电脑端渲染
    重新生成成功。Windows exe 重建为 9,891,328 字节。
  - 第 3 轮报告对应修复前代码；修复后的代码由第 4 轮继续审查。
- 第 4 轮（2026-12-21，主模型 `subagent` + `subagent_codex`）：快照 `HEAD=1d2967c8...`、
  `git diff HEAD` SHA-256 `c9918cf4...`、未跟踪范围 `7804df4d...`。Codex 报告 3 个
  严重问题 + 3 条建议；DeepSeek 报告 1 个严重问题 + 4 条建议。已核实处置：
  - Codex 严重 1 + DeepSeek 严重 1（冷却到期时来源抓取失败会被常规退避拖后；多目标
    过期冷却吞掉仍在未来的冷却）：**属实，已修**。新增 `autoStartSourceRetryAt()` /
    `earliestAutoStartSourceRetry()`；来源失败后逐目标合并，未来冷却取截止，已到期
    冷却在来源仍失败时用 30 秒探测，多目标取最早；补纯函数与多目标测试。
  - Codex 严重 2（合并余额行无数据时错误占两屏）：**属实，已修**。新增
    `showMergedFailureView()`，第一屏保持 `ds -- or --` 占位，错误只在第二屏；补测试。
  - Codex 严重 3（HTTP 头接受裸 LF、空/含空白字段名；`Transfer-Encoding :` 被跳过）：
    **属实，已修**。字段行要求 CRLF、字段名必须为 HTTP token、值和状态行拒绝非法控制
    字符、头内 NUL 拒绝；补字段名、Transfer-Encoding 空格、裸 LF、控制值、NUL 用例。
  - Codex 建议：只改行间隔/顺序保留仍配置目标的失败/冷却（`remapAutoStartFailedRows`）
    **已修**；相同 `cli_server` 不重置、端点变化才重置 **已修**；`failedResetAt` 统一
    记录触发 reset **已修**；重复 JSON 字段拒绝（`decodeWarmupRequest`）**已修**；
    CLI 原始主机规范化（IDN/%/数字简写）**已补文档**；`%`/数字简写用例当时已补，
    IDN 用例在第 5 轮补齐。
  - DeepSeek 建议：CLI 20 秒超时与自动开始同步等待 **已补文档/超时文案**；成功后的
    5 分钟发送冷却 **已补文档**；配置文件先 `stat` + `io.LimitReader` 再检查 1 MiB
    **已修**（用例在第 5 轮补齐）；验收清单需说明 `main.cpp` 生产顺序无原生覆盖
    **已补注**；`mergeAutoStartRetry` 依赖的 `autoStartSourceRetryAt`/
    `earliestAutoStartSourceRetry` 已补纯函数测试，函数本身未直接测试。
  - 仍保留的缺口：`main.cpp` 中 POST/冷却/来源 due 的实际调用顺序仍无原生编译覆盖；
    本轮增加了对应纯函数与多目标测试，但未做 `planAutoStart` 重构。Windows 实机与
    设备端到端仍未验证。
  - 第 4 轮修复后验证：native 140、CLI 49、固件构建成功（RAM 13.0%，Flash 82.8%）、
    glyph check 134、Go `test`/`race`/`vet`/Windows cross-build、20 帧电脑端渲染
    重新生成成功。Windows exe 重建为 9,902,592 字节。
  - 第 4 轮报告对应修复前代码；修复后的代码由第 5 轮继续审查。
- 第 5 轮（2026-12-21，主模型 `subagent` + `subagent_codex`）：快照 `HEAD=1d2967c8...`、
  `git diff HEAD` SHA-256 `6b10398d...`、未跟踪范围 `8c1b2355...`。Codex 报告 4 个
  严重问题 + 2 条建议；DeepSeek 报告 1 个严重问题 + 2 条建议。已核实处置：
  - Codex 严重 1 + DeepSeek 严重 1（active 观察把成功后的 5 分钟发送冷却清掉）：
    **属实，已修**。自动开始状态迁移抽成纯函数 `AutoStartRuntimeState` /
    `advanceAutoStart()` / `applyAutoStartSend()`；active 只清失败，成功发送限流保留到
    到期。补「成功 → active → 5 分钟内缺失不再发送」序列测试。
  - Codex 严重 2（冷却期间观察到的滚动 reset R2 在截止时丢失）：**属实，已修**。
    `pendingRollingResetAt` 保存被限流延期的滚动 reset，截止后仍匹配且未消耗时发送；
    补 R1 失败 → 冷却内 R2 → 截止时 R2 的序列测试，以及消耗/disabled 丢弃分支。
  - Codex 严重 3（Antigravity 缺失回退掩盖另一主机的已配置 7d 损坏）：**属实，已修**。
    解析结果保留每个已配置桶的损坏证据和「出现过任一 bucket」；源级评估汇总
    `invalidMask`，缺失回退被另一主机的同窗口损坏拦截；健康完整主机仍可直接接管。
    补 bad+missing、仅一个坏桶、`gemini-5h`/分模型桶、跨主机损坏用例。
  - Codex 严重 4（子进程输出进入 HTTP 响应/默认日志）：**属实，已修**。退出码失败改为
    结构化文案（目标/退出码/耗时），移除 `failureDetail`；响应和默认日志不再含
    stderr/stdout 原文。更新测试断言不泄漏任意输出。
  - Codex 建议：归档删除/移动失败中止轮转并退避 **已修**；状态行要求状态码后分隔
    空格 **已修**；正文直接用接收缓冲区解析 **已修**；补对应测试。
  - DeepSeek 建议：只含 `gemini-5h` 等被忽略桶也能走缺失回退 **已修**；配置 1 MiB
    用例 **已补**；IDN/punycode CLI 用例 **已补**；`.tools` 记录 **已修**；额外检查
    发现原任务记录把 `mergeAutoStartRetry` 写成「已补纯函数测试」不准确——实际测试
    覆盖其依赖的 `autoStartSourceRetryAt`/`earliestAutoStartSourceRetry`，函数本身和
    `remapAutoStartFailedRows`/相同 `cli_server` 保留仍无直接测试。
  - 仍保留的缺口：`main.cpp` 的网络 POST / 来源 due 调用顺序仍无原生编译覆盖；自动
    开始状态迁移已有原生序列测试。Windows 实机、设备端到端、真实上游响应未验证。
  - 第 5 轮修复后验证：native 146、CLI 49、固件构建成功（RAM 13.0%，Flash 82.8%）、
    glyph check 134、Go `test`/`race`/`vet`/Windows cross-build、20 帧电脑端渲染
    重新生成成功。Windows exe 重建为 9,902,592 字节。
  - 第 5 轮报告对应修复前代码；修复后的代码由第 6 轮继续审查。
- 第 6 轮（2026-12-21，主模型 `subagent` + `subagent_codex`）：快照 `HEAD=1d2967c8...`、
  `git diff HEAD` SHA-256 `3e6c23f3...`、未跟踪范围 `377baab2...`/`5dcc68ed...`。
  Codex 报告 4 个严重问题 + 2 条建议；DeepSeek 报告 2 个严重问题 + 3 条建议。已核实
  处置：
  - Codex 严重 1 + DeepSeek 严重 2（成功冷却等待中的目标在来源失败时被漏掉）：
    **属实，已修**。状态增加 `awaitingObservation`，`applyAutoStartSend()` 与 `kWait`
    置位、`kClear` 清除；`autoStartRetryCooldown()` 覆盖成功冷却/待发送，来源失败
    `mergeAutoStartRetry` 逐目标纳入。补成功→立即抓取失败、成功冷却内 R2、等待退出的
    序列测试。
  - Codex 严重 2（Antigravity 把“有桶 ID”当“有可用桶”）：**属实，已修**。ignored 桶
    也走 `parseBucket()`，只有 valid/disabled 才记 `anyUsableIgnoredBucket`；接受策略
    要求 `usableUnconfigured`，候选排序也考虑缺失回退资格。补空壳 ignored、坏 ignored
    用例。
  - DeepSeek 严重 1（3p-5h 跨主机 invalid 被缺失掩盖）：**属实，已修**。缺失阻断从
    7d 扩展到所有已配置窗口（含 3p-5h 位），补 5h 跨主机用例。
  - Codex 严重 3（串口重提交等价端点不同写法会重置）：**属实，已修**。新增
    `sameUrl()`，按解析后的主机大小写/端口/空配置比较；补等价/换端点用例。
  - Codex 严重 4（JSON 正文原始控制字符被 cJSON 当空白接受）：**属实，已修**。
    `parseWarmupResponse()` 按声明长度扫描，字符串内拒绝所有未转义 C0，字符串外只允许
    SP/HTAB/CR/LF；补尾部 `0x01`、字符串内 `0x01`、合法尾随换行用例。
  - Codex 建议：HTTP 层区分公开/内部错误 **已修**，新增 `warmup.Failure` 公开类型，
    服务器只回传该类型、其他统一 `warmup failed`；日志归档 rename 失败测试 **已补**
    （测试注入点 + 断言当前日志继续写）；调度入口测试 **已向纯函数推进**（awaiting
    与冷却合并 helper；`main.cpp` 实际网络顺序仍无直接测试）。
  - DeepSeek 建议：README 的耗时口径/日志示例 **已改**；日志 rename 分支 **已补**；
    成功冷却 pending/5h 用例 **已补**；`mergeAutoStartRetry` 目标筛选 **已抽 helper**；
    `warmup` 不再捕获不用的 stderr **已改**；Codex 模型缓存 1 MiB 上限 **已补测试**。
  - 仍保留的缺口：`main.cpp` 的实际网络 POST/来源 due 顺序、`remapAutoStartFailedRows`
    和生产配置入口仍无原生直接覆盖；`mergeAutoStartRetry`/等价端点已抽纯 helper 并测试，
    函数本体/配置调用接线未直接测。Windows 实机、设备端到端、真实上游响应未验证。
  - 第 6 轮修复后验证：native 152、CLI 49、固件构建成功（RAM 13.0%，Flash 82.9%）、
    glyph check 134、Go `test`/`race`/`vet`/Windows cross-build、20 帧电脑端渲染
    重新生成成功。Windows exe 重建为 9,901,568 字节。
  - 第 6 轮报告对应修复前代码；修复后的代码由第 7 轮继续审查。
- 第 7 轮（2026-12-21，主模型 `subagent` + `subagent_codex`）：快照 `HEAD=1d2967c8...`、
  `git diff HEAD` SHA-256 `baf701af...`、未跟踪范围 `1a917a0c...`/`43c86cb2...`。Codex
  报告 3 个严重问题 + 3 条建议；DeepSeek 报告 0 个严重问题 + 5 条建议。已核实处置：
  - Codex 严重 1（`/warmup` 把 StartErr/WaitErr 原文/路径当公开信息）：**属实，已修**。
    `warmup.Failure` 改为私有 public/detail 字段，按固定类别生成公开文案；启动/等待
    私有详情只进日志；`agy models` 的 timeout/start/cancel/wait 也改为结构化公开失败；
    服务器只回传 `Failure.PublicMessage()`。补启动错误/引擎 HTTP 集成测试。
  - Codex 严重 2（串口接受 `127.1` 等非规范数字主机）：**属实，已修**。设备入口按
    URL 数字主机判定，要求标准四段十进制 IPv4；`127.1`/`0x7f000001`/前导零/末尾点
    拒绝，`127.0.0.1`/`box1` 保留；补测试。
  - Codex 严重 3（空 `bucketId` 触发 Antigravity 回退）：**属实，已修**。解析跳过空
    ID，补空 ID + disabled 对照用例。
  - DeepSeek 建议 1（`status.rows` 96 字节不够，合法 4 行最长 107 字符被清空）：
    **属实，已修**。新增 `kMaxFormattedRowsLength`（107），status 缓冲区 108；补 4 行
    `deepseek+openrouter@86399s` 往返测试。
  - DeepSeek 建议 2（`agy models` 超时/启动/取消/wait 被折叠为通用错误）：**已修**；
    补 `agy models` 超时结构化失败用例。
  - DeepSeek 建议 3（README ignored 桶描述与代码相反）：**已修**；只有 valid/disabled
    内容才算可用。建议 5（`postCliServer` 逐字节从头扫头）：**已修**，改为只扫描末尾
    4 字节。
  - Codex 建议：现有裸 LF 用例未进入字段解析 **已改**（补合法头终止符；`b` 拆分）；
    日志轮转失败只退避不告警 **已把 README 收敛为实际行为**；生产调度顺序测试
    **仍缺**（`main.cpp` POST/来源 due/remap/配置入口未直接覆盖）。
  - 仍保留的缺口：`main.cpp` 生产接线（自动开始网络顺序、Antigravity 选择/接受、
    `/warmup` 响应读取、合并行失败侧、配置入口）仍无原生直接覆盖；Windows 实机、
    设备端到端、真实上游响应未验证。
  - 第 7 轮修复后验证：native 154、CLI 49、固件构建成功（RAM 13.0%，Flash 82.9%）、
    glyph check 134、Go `test`/`race`/`vet`/Windows cross-build、20 帧电脑端渲染
    重新生成成功。Windows exe 重建为 9,905,152 字节。
  - 第 7 轮报告对应修复前代码；修复后的代码由第 8 轮继续审查。
- 第 8 轮（2026-12-21，主模型 `subagent` + `subagent_codex`）：快照 `HEAD=1d2967c8...`、
  `git diff HEAD` SHA-256 `cb1c32be...`、未跟踪范围 `6f09e3ed...`/`7264838c...`。Codex
  报告 2 个严重问题 + 2 条建议；DeepSeek 报告 1 个严重问题 + 3 条建议。已核实处置：
  - Codex 严重 1 + DeepSeek 严重 1（CLI/设备数字主机规范化不一致，`0x`/`0X` 裸写
    与 `127.0.0.1..`）：**属实，已修**。固件把裸 `0x`/`0X` 视为数字主机后走四段
    校验拒绝；CLI 对规范化后的 `url.hostname` 应用同一数字主机判定，拒绝
    `127.0.0.1..`，`0x` 按标准 URL 规范成 `0.0.0.0` 后允许；补双端用例。
  - Codex 严重 2（Windows 并发首次启动时非创建者持有 mutex 句柄导致两个副本都
    退出）：**属实，已修**。`acquireInstanceMutex()` 在 `ERROR_ALREADY_EXISTS` 时
    立即关闭句柄并返回 nil lock；补 Windows 双创建/关闭句柄用例（Windows 目标编译）。
  - Codex 建议 1（`agy models` 启动失败经真实 HTTP）：**已补**，server/engine 集成
    用例覆盖 `agy models` 启动失败只回传 `could not start agy models`。
  - DeepSeek 建议：README 失败清除条件/端点等价说明 **已改**（显式 :80 是另一个
    端点）；任务记录下一步 **已同步**；`agy models` 启动失败引擎用例 **已补**；
    `candidateFallback` 分支保留（先到空壳 candidate 与后到合格 fallback 的
    usable 都为 0 时仍需要该 tie-breaker），后续可补注释；生产接入测试仍缺。
  - 仍保留的缺口：`main.cpp` 生产接线（自动开始网络顺序、Antigravity 选择/接受、
    `/warmup` 响应读取、合并行失败侧、配置入口/失败行重映射）没有原生直接覆盖；
    Windows 实机、设备端到端、真实上游响应未验证。
  - 第 8 轮修复后验证：native 154、CLI 49、固件构建成功（RAM 13.0%，Flash 82.9%）、
    glyph check 134、Go `test`/`race`/`vet`/Windows cross-build、Windows 测试编译、
    20 帧电脑端渲染。Windows exe 重建为 9,905,664 字节。
  - 第 8 轮报告对应修复前代码；修复后的代码尚未再开第 9 轮审查。主 agent 判断第 8
    轮修复后可交付（剩余为已披露的测试/实机缺口）；用户 2026-12-22 确认与后续显示
    改动、CLI 修复一起提交并推送。
- 仍未验证：真实设备屏幕/串口/自动开始链路；Windows 托盘/自安装/HKCU Run/单实例/
  剪贴板/防火墙/真实 Codex 与 agy；daily/prod 互补响应；真实账号下 disabled 7d
  是否会出现。用户需要在 Windows/硬件上验收。

## 改动前基线（2026-12-20 实施前）

> 以下为改动前代码与当时工作区的核实结果；当前实现见阶段 2/3 与代码，不要把它当成现状。

- HEAD：`1d2967c`（2026-12-07），工作区只有两处与本任务无关的未跟踪文件：
  `.idea/git_toolbox_prj.xml`、`cli/pnpm-workspace.yaml`；本任务不触碰。
- 并行检查（2026-12-20）：`list_agents` 只有 root 本身，无后台 job；最近没有可见的其他
  agent 在本仓库执行。检查范围仅为本会话可见的 agent/job 列表。
- 行配置集中在 `firmware/src/row_config.h` 与 `cli/src/cli.ts`：
  - 来源 `chatgpt` / `claude` / `antigravity` / `deepseek` / `openrouter`，最多 4 行。
  - 语法 `source[:window][@interval]`；`chatgpt`/`claude` 支持 `:7d`/`:5h`，
    `antigravity` 仅 `:7d`（只用 `gemini-weekly` 桶）；余额来源不带窗口。
  - `formatRows` 回显规范写法，总是带 `@间隔`。
  - CLI `login --provider` 只接受 claude / codex / chatgpt / antigravity。
- Antigravity 当前只解析 `gemini-weekly`：
  - `firmware/src/antigravity_protocol.h` 的 `parseQuotaSummary` 只匹配 `gemini-weekly`；
    显式忽略 `3p-weekly` 和分模型桶。
  - 徽标由 `rowBadgeLetter` 决定（Antigravity → `G`），绘制在
    `firmware/src/window_render.h` 的 `drawBadge`：9×12 白色实心块 + 黑色镂空字母。
  - 充值余额来自 `loadCodeAssist` 的 `paidTier.availableCredits`（`GOOGLE_ONE_AI`，
    ÷100 = 美元）；当前只在 Gemini 7d 剩余 0% 时切到余额形态。
- 余额行：`firmware/src/main.cpp` 的 `drawBalanceLine` 每行一个来源；多 key 用 `+`
  拼接、≥2 个 key 时每个金额保留一位小数；`*` 标记陈旧。行与来源一一对应
  （`RowView` 只有一个 `balances` 指针）。

## 已核实的上游事实

### Antigravity 3p（Claude/GPT）额度

- `retrieveUserQuotaSummary` 的桶包括 `gemini-5h`、`gemini-weekly`、`3p-5h`、
  `3p-weekly`；分组显示名是 `Gemini Models` 与 `Claude and GPT models`（`3p` =
  Claude/GPT）。来源：嵌入 proto descriptor 与多个开源实现：
  - https://raw.githubusercontent.com/wanzdoan/agy2dsh/395e102c1c992d09f30c7905279055fe3c52a555/docs/agy-usage-re.md
  - https://raw.githubusercontent.com/wassim-azi/agy-powerline/9c2f9867e76c1cb4eba60665fb689054f07555b1/docs/guides/antigravity-quota.md
  - https://github.com/pingdotgg/t3code/issues/23080
- 桶字段：`bucketId`、`displayName`、`window`（`weekly`/`5h`）、`remainingFraction`、
  `resetTime`、`disabled`（bool）。同一响应同时给 Gemini 和 Claude/GPT 两组。
- 尚未开始过的窗口：`remainingFraction: 1` 且 `resetTime: "1970-01-01T00:00:00Z"`；
  应视为「没有重置时间」而不是 1970 已过期。来源：
  https://raw.githubusercontent.com/mikkovedru/recharge-ai-task/refs/heads/master/doc/investigations/2026-12-05_antigravity-and-agy-verification.md
  与 https://github.com/stablyai/orca/commit/fbb39a4525b681feaf8add239af8058a5163b19a
- 当该组 weekly 耗尽时，上游把同组 5h 桶标记为 `disabled: true`；`disabled` 桶也可能
  仍带 `remainingFraction`（实测见过 0 和 1），且可能省略 `resetTime`。
- 当前 `claude::parseTimestamp` 对 1970-01-01 返回 false；`antigravity::bucketWindow`
  目前会把带 resetTime 但解析失败的桶判为无效，3p 接入时必须显式处理 1970 与
  `disabled`，不能直接复用当前口径。

### 窗口倒计时只在首次模型请求后开始（自动刷新调研）

- Claude：5 小时窗口从发送第一条消息开始计时（官方支持文档）。
  https://support.claude.com/zh-TW/articles/11647753-使用量和長度限制如何運作
- ChatGPT：5 小时窗口在上一周期结束后由下一次使用该额度的请求开启（官方帮助中心）；
  周额度重置也从恢复后的首次使用请求算起。
  https://help.openai.com/en/articles/20001516-managing-usage-with-gpt-6-astra-in-chatgpt-and-codex
- Antigravity：Google 官方说明 AI developer tools 的 7 天周期从首次 prompt/请求开始；
  8 球池（Gemini 与 Claude/GPT）各自独立，某个池的窗口在重置后首次向该池模型发请求时
  才开始；调用用量接口不会开启窗口。来源：
  - https://docs.cloud.google.com/gemini/enterprise/docs/quotas-and-pay-as-you-go-usage
  - https://raw.githubusercontent.com/yetone/magpie/e09b5942a840925bb0e891dcc5555a747707fd6e/internal/provider/agy_warmup.go
- 已有项目用「最小计费请求」开启 5 小时窗口：
  - windowping（https://pypi.org/project/windowping/）记录了各提供商的
    usage 接口（免费、不开启窗口）与最小 ping（会消耗少量额度）；Codex raw API
    `POST .../backend-api/codex/responses` 的 `max_output_tokens=16` 实测约 16 tokens；
    Claude 的 print mode 不计入订阅窗口，可靠路径是交互式 Claude Code turn 或
    未验证的 raw `/v1/messages`（带 `anthropic-beta: oauth-2025-04-20`、`max_tokens=1`）。
  - https://raw.githubusercontent.com/ooodnakov/windowping/master/docs/provider-research.md
- 初步判断：技术上前三种订阅来源都有路径，但设备侧只有 OAuth 凭据与 HTTPS：
  - ChatGPT raw responses 路径证据最充分，设备可直接发；
  - Claude raw `/v1/messages` 能否锚定订阅窗口未验证（CLI 交互路径 ESP32 无法运行）；
  - Antigravity 需要按池选模型并发送生成请求（magpie 通过 agy CLI 发），设备需要
    补齐生成端点、模型清单、请求体，且会消耗额度；
  - 余额类（DeepSeek/OpenRouter）没有倒计时，不适用。
  - 代价：每次 ping 消耗少量额度/积分，会按设计提前开始/重置窗口；订阅 OAuth 凭据
    用于原始推理请求存在服务条款与内部接口变更风险；需要 opt-in、weekly 保护、
    每轮只 ping 一次等安全条件。详细结论与建议待阶段 1 汇报。
- 阶段 1 结论（2026-12-20）：
  - 「自动刷新」若指轮询 usage，设备已经在做，且不会开启窗口；若指让倒计时自动开始，
    必须发送真实模型请求。技术上可行，但属于功能扩展，且会消耗额度/改变重置时刻。
  - ChatGPT：证据最充分，raw `POST chatgpt.com/backend-api/codex/responses`
    （OAuth + Chatgpt-Account-Id，`max_output_tokens=16`，实测约 16 tokens）可开启；
    是内部接口，有变更与条款风险。
  - Claude：可靠的订阅窗口开启路径是交互式 Claude Code turn；`claude -p` 不计入订阅；
    raw `/v1/messages`（OAuth + `anthropic-beta: oauth-2025-04-20`、`max_tokens=1`）
    是否能锚定 5h 窗口未验证。ESP32 无法运行 Claude Code。
  - Antigravity：每个模型池必须分别用该池自己的模型发请求（Gemini 与 Claude/GPT
    互不开启）；magpie 是通过 agy CLI 发，设备侧要补齐生成端点、模型和请求体，
    不确定性最高，且有使用 agy 账号被风控的风险。
  - DeepSeek / OpenRouter 是余额，不存在倒计时。
  - 建议：默认不做；若用户要立项，先做 ChatGPT（证据最强），Claude 需用户授权后
    做受控实测，Antigravity 最后再评估。实现时应显式 opt-in、weekly 保护、
    reset 后延迟、每轮只 ping 一次、失败退避。

## 待用户确认的产品决定（阶段 1）

用户 2026-12-20 17:29 的回答（已确认）：

| # | 问题 | 用户决定 |
| --- | --- | --- |
| 1 | 合并余额行在 `rows` 里的写法 | **`deepseek+openrouter`**；一个 `@interval` 同时作用于两边 |
| 2 | 合并行存在时某平台配了 2 个及以上 key | **配置时直接拒绝**，保留原配置，并说明是哪个平台冲突 |
| 3 | 合并行的异常/陈旧表现 | 采用推荐：陈旧侧标签后 `*`；有异常侧时视图 2 显示该侧 `ds`/`or`、过期时间、状态词 |
| 4 | 3p 额度的配置写法 | **`antigravity:3p-7d`**（用户原话）；即沿用 `antigravity` 来源，窗口写法扩展为 `3p-7d` / `3p-5h`；`antigravity:7d` 仍是 Gemini |
| 5 | 3p 支持哪些窗口 | **7d + 5h**；`antigravity:3p-7d` 与 `antigravity:3p-5h` 都支持 |
| 6 | 3p weekly 用尽时是否复用充值余额切换 | **复用 Gemini 规则**（0% 时显示 credits ÷100） |
| 7 | 自动开始窗口 | **立项，但改为设备—Windows CLI 服务器协作**：设备配置新增「CLI 服务器」选项；设备发现某一家需要初始化时，向 CLI 服务器发命令，由服务器调用本地 shell 做初始化；完成后返回成功；不成功则对应行的第二屏显示中文 **「自动触发倒计时失败」**（不要闪烁） |

### 自动开始窗口的新需求（按用户最新设计）

用户 2026-12-20 17:39 的进一步回答：

| # | 问题 | 用户决定 |
| --- | --- | --- |
| 8 | CLI 服务器形态 | **希望做成自包含安装 exe**：运行后除托盘 logo 外不显示任何窗口；申请开机启动；服务器在 Windows 上运行 |
| 9 | 初始化命令 | **服务器内置各 CLI 命令**（不是每个目标写外部 shell 命令） |
| 10 | 设备配置 | **只配 `--cli-server URL`，不做鉴权** |
| 11 | 触发条件 | 选推荐项 1（未开始窗口 + 滚动检测），但**只对 7d 窗口触发，且仅限已配置、监视的额度** |
| 12 | 失败显示与重试 | **只在触发的那一行第二屏显示**「自动触发倒计时失败」；自动重试 |

据此确定的产品行为：

- 触发方：设备。设备在抓取用量后，对 `rows` 中每个已配置的 **7d** 窗口判断是否
  「需要初始化」，只对监视中的额度发命令；5h 窗口不触发。
- 初始化目标：`chatgpt`、`claude`、`antigravity-gemini`（`antigravity:7d`）、
  `antigravity-3p`（`antigravity:3p-7d`）。每个目标一个请求；不按窗口重复发。
- 触发条件：窗口缺失、重置时间未知（如 agy 的 1970）、重置时间已过期；或 100%
  剩余且连续抓取间 reset 时间不断后移（滚动未开始）。已 active（reset 在将来）或
  disabled 不触发。
- 执行方：Windows 上的自包含托盘应用。它内置 Codex CLI / Claude Code / agy CLI
  的初始化命令，收到设备命令后执行，完成后返回成功/失败。
- 失败表现：只在触发那一行的第二屏显示固定中文「自动触发倒计时失败」，不闪烁；
  沿用现有第二屏轮换/常驻规则；自动重试；成功或抓到窗口已开始后清除。若该行
  来源本身随后出现登录失效/网络错误/数据异常，第二屏优先显示来源错误，自动开始
  失败保留在 `status.auto_start`（用户 2026-12-21 确认）。
- 设备配置新增 `--cli-server URL`，不做鉴权；未配置时不触发自动开始。URL 省略端口
  时默认 8787（服务器默认端口），也可显式写其他端口。
- 仍需确认：单个自安装 exe 的具体形态、托盘右键菜单、是否允许本地 JSON 配置覆盖
  CLI 路径/模型/端口/受信目录、Windows 防火墙处理、Claude 支持是否本轮纳入、
  Windows 实机验证由用户执行（当前 Linux 环境无法跑托盘和真实 CLI）。

## 阶段 2 定稿方案（2026-12-20 用户确认进入实施）

### 1. Antigravity 别名

- `gemini`、`agy` 作为 `antigravity` 的别名，同时用于 `--rows` 和 `login --provider`。
- 回显统一写规范名 `antigravity`；不改变现有 Gemini 7d 行的任何行为。

### 2. 合并 DeepSeek / OpenRouter 余额行

- 新行写法 `deepseek+openrouter`，一个 `@interval` 同时作用于两边；`rows` 回显保持
  `deepseek+openrouter@50s`。
- 显示：`ds` / `or` 短标签（6×12），金额 7×14、单 key 两位小数；金额放不下时按
  7×14 → 6×12 → 5×8 缩小，标签 6×12 → 5×8。缺失的一侧显示 `--`；陈旧侧在标签后标 `*`。
- 异常：有异常侧时整行进入视图 2，显示该侧短名、过期时间、状态词；两侧都异常取
  先出现者（ds 先于 or）。数据视图仍留在视图 1。
- 多 key：任一平台配置 ≥2 个 key 时拒绝该配置（CLI 在本次同时传入冲突字段时先拦；
  设备侧对最终配置做权威校验，保留原配置）。
- 允许合并行与单独余额行共存（同源间隔仍取最短）；最多 4 行不变。
- 新增共享渲染/布局头，电脑端 `render_rows_host.cpp` 同步输出合并行场景做视觉核对。

### 3. Antigravity Claude/GPT（3p）额度

- 新窗口写法 `antigravity:3p-7d`、`antigravity:3p-5h`；`antigravity:7d` 仍是 Gemini。
  3p 两个窗口都支持，`7d` 为默认。3p 与 Gemini 是两个独立额度池，可同时上屏。
- 徽标：G，上半边反色、下半边正常；9×12、占 13px，其余布局与现有徽标相同。
- 解析 `3p-weekly` / `3p-5h`；`resetTime` 为 1970 时按未知倒计时（`resetAt=0`）；
  上游标 `disabled` 的 5h 桶显示占位；分模型桶仍忽略。
- 3p weekly 剩余 0% 时复用 Gemini 的充值余额切换（credits ÷100），拿不到余额显示 `--`。
- 一个 Antigravity 响应同时更新 Gemini 与 3p 数据；同一来源占多行时抓取间隔取最短。
- `status` 增加 3p 两个窗口的回显；现有 Gemini 字段保留。

### 4. 自动开始 7d 窗口（设备 + Windows CLI 服务器）

**设备侧**

- 新增全局配置 `--cli-server URL`（存 NVS，`status` 回显，`erase` 清除）；不做鉴权；
  未配置时不触发，行为与现在一致。
- 只对 `rows` 里已配置、监视中的 **7d** 窗口触发；5h 不触发。
- 触发条件：抓到的窗口缺失（成功解析的用量响应里没有这个已配置窗口；整次抓取
  失败时不触发、保持原错误）、`resetAt==0`（含 agy 的 1970）、`resetAt` 已过期，或
  剩余 ≥99.5% 且本次 `resetAt` 比上次更晚（滚动未开始）。已 active（reset 在未来）
  或 disabled 不触发。每次触发成功后忽略下一次滚动变化（reset 没动时保留忽略状态，
  直到真正前进），避免把初始化导致的 reset 变化再次误判；失败后在下一次来源抓取时
  自动重试，冷却约 5 分钟，失败会把下一次来源抓取提前到不晚于冷却结束。
- 目标映射：`chatgpt:7d` → `chatgpt`；`antigravity:7d` → `antigravity-gemini`；
  `antigravity:3p-7d` → `antigravity-3p`。`claude:7d` 设备直接跳过（本轮逻辑明确排除）。
  一个目标每次只发一个请求，不因同一目标的多行重复。
- 设备 `POST {cli_server}/warmup`，JSON `{"target":"...","window":"7d"}`，每个目标同步
  等待（最长约 210 秒；多目标依次累加；超时按失败）。成功：立即安排一次用量重抓；
  失败：仅在触发那一行的视图 2 显示固定中文「自动触发倒计时失败」，不闪烁；成功或
  抓到窗口已开始后清除。
- 本轮 Claude 服务器不支持，设备也直接跳过 `claude:7d`；不发送请求、不显示失败。
- `list`/`status` 回显 `cli_server` 与各目标的自动开始状态（便于验证；不返回任何密钥）。
- 新增界面状态词「自动触发倒计时失败」并同步 `ui_glyphs.h`。

**Windows CLI 服务器（新 `cli-server/` Go 模块）**

- 单个自包含 Windows GUI exe（Go + 纯 Go systray；已验证可交叉编译，测试产物约 4MB）。
- 第一次运行：复制到 `%LOCALAPPDATA%\Programs\QuotaCliServer\quota-cli-server.exe`，
  写入当前用户 Run 启动项，启动已安装副本；不显示控制台/主窗口/安装向导。
- 托盘图标 + 右键菜单：复制设备地址、打开配置文件夹、打开日志、退出。默认端口 8787。
- 内置命令：`chatgpt` 用 Codex CLI（按 `~/.codex/models_cache.json` 选最轻模型，
  windowping 同款 `codex exec` 参数）；`antigravity-gemini` / `antigravity-3p` 用
  agy CLI（从 `agy models` 选各自池最轻模型，`agy -p "hi" --model <id>`）；
  未知/不支持的 target 返回失败。子进程无控制台窗口。
- 可选配置 `%APPDATA%\QuotaCliServer\config.json`：端口、CLI 路径、模型、工作目录、
  命令超时；不配时自动检测。日志写本地文件，不记录凭据；输出做脱敏。
- 首次运行由 Windows 防火墙弹窗放行；不改系统防火墙规则，不需要管理员。
- 托盘图标先用简单额度屏图标，可替换。Windows 10/11 x64。

### 验证计划

- 固件原生测试：行语法/别名/3p 窗口、3p 解析（1970/disabled/分模型桶）、徽标样式、
  合并行布局/格式/多 key 冲突、自动开始触发判断与失败状态、现有保留行为。
- 电脑端渲染：`render_rows_host.cpp` 输出合并余额行和半反色徽标场景，人工核对。
- CLI 测试：`pnpm --dir cli check`，覆盖别名、3p 窗口、合并行、`--cli-server`、
  多 key 拒绝与 provider 别名。
- Go 测试：HTTP 路由/目标白名单/无效请求/并发/超时/失败、配置解析、模型选择、
  假 CLI 的命令执行与失败返回。
- 构建：`GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-H=windowsgui"`
  交叉编译出 exe；当前环境需用 `.tools/go` 的 Go 1.25.5 和可写 GOCACHE（系统 Go 1.27.4
  在 Windows 目标缺包）。`.tools/` 不提交。
- 真机/Windows 验证：设备侧实机（串口、屏幕、`list`）；Windows 上托盘、自安装、
  开机启动、防火墙、真实 Codex/agy CLI 由用户执行；Linux 环境不能替代。
- 审查：按迭代流程至少两轮（首轮同模型，第二轮起不同系列）与 alint（有规则时）。

## 目标体验草案

- OLED：`docs/prototypes/2026-12-3p-badge-and-merged-balance.html`。覆盖全反色 G 与
  半反色 G 对照、3p 7d/5h/未开始/disabled 状态、三行/四行混排、合并余额行
  正常/陈旧/缺失/视图 2/长金额缩放、自动开始失败的 7d 行第二屏。
- Windows CLI 服务器：`docs/prototypes/2026-12-windows-cli-server.html`。覆盖托盘与
  右键菜单、自安装/登录启动、设备触发流程、内置命令/配置覆盖和 `--cli-server`。
- 自动刷新已按新设计立项（设备 + Windows CLI 服务器），不再是只出调研结论。
- 必须保留：现有 5 个来源、窗口、@间隔、别名解析之外的既有行为；Gemini 7d 行的
  布局、充值余额切换；多 key 余额的 `+`、两位/一位小数、`*`；双视图、loading 线、
  4 行布局。

## 验收清单（自动化已覆盖；真机/Windows 待验）

| # | 预期来源 | 条件 | 可观察结果 | 状态 |
| --- | --- | --- | --- | --- |
| A1 | 本次需求 1 | `--rows "gemini:7d,agy"` / `login --provider agy` | 与 `antigravity` 等价，回显仍是规范名 `antigravity` | CLI/firmware 解析测试通过；真机待验 |
| A2 | 本次需求 3 | `deepseek+openrouter` | 单行显示 `ds  123.45 or  45.67`，单 key 两位小数 | 电脑端渲染/CLI/固件测试通过；真机待验 |
| A3 | 本次需求 3 | 合并行 + 某平台多 key | 配置被拒绝，原配置保留 | CLI/固件测试通过；真机待验 |
| A4 | 本次需求 4 | `antigravity:3p-7d` / `antigravity:3p-5h` | 读到 3p-* 额度，徽标上半反色/下半正常 G | 解析/渲染测试通过；真机待验 |
| A5 | 本次需求 4 | 3p 桶 1970 / disabled / 缺失 | 显示未知倒计时 / 占位，不显示 1970 或假 100% | 解析测试通过；真机待验 |
| A6 | 本次需求 4 | 3p weekly 0% | 右侧切到 credits ÷100，无余额显示 `--` | 解析/渲染测试通过；真机待验 |
| B1 | 保留行为 | 原有 `antigravity:7d`、余额多 key、双视图 | 与改动前一致 | 既有 native/CLI/Go 测试通过；真机待验 |
| C1 | 本次需求 2 | 配置 `--cli-server` 后 7d 窗口未开始 | 设备向 `/warmup` 发命令；5h/已 active/disabled 不触发 | 纯函数/状态机测试通过；真机端到端待验 |
| C2 | 本次需求 2 | CLI 服务器失败 | 只有触发那一行第二屏显示「自动触发倒计时失败」 | 视图/状态测试通过；真机待验 |
| C3 | 本次需求 2 | 初始化成功 / 抓到窗口已开始 | 失败状态清除，窗口开始显示倒计时 | 纯函数测试通过；真机待验 |
| C4 | 本次需求 2 | Windows 自安装 exe | 托盘图标、开机启动、右键菜单、内置 Codex/agy 命令可用 | Go 测试/交叉编译通过；Windows 实机待验 |

注：C1/C2/C3 的自动开始状态迁移（成功后限流、失败重试、冷却内延期滚动、等待排期、
行视图两帧）已有纯函数/序列测试；`sameUrl()` 等纯 helper 已有测试。`main.cpp` 的实际
网络 POST/来源 due 顺序、`remapAutoStartFailedRows` 和生产配置入口仍无原生编译覆盖。
设备端到端、真实上游和 Windows 实机仍待验证。
