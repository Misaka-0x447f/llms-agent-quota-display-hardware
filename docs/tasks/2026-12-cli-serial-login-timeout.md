# 任务记录：CLI 登录下发凭据串口超时

## 当前阶段与下一步

- 阶段 2：第 1～5 轮审查意见已处置；可以交付。用户 2026-12-22 在本机实际运行
  `login --provider antigravity` **成功**，设备 `antigravity_needs_login=false`，并抓到
  `antigravity_3p_seven_day` 等数据。用户 2026-12-22 确认把当前全部未提交改动
  （含本 CLI 修复）一起提交并推送 `origin/main`，撤销此前暂不提交的选择。
- 2026-12-22 随后按用户指定的行顺序把设备 `rows` 配置为
  `antigravity:7d@3m,antigravity:3p-7d@3m,chatgpt:7d@3m,deepseek+openrouter@50s`
  （窗口 3 分钟、合并余额 50 秒）；`list` 回读确认 4 行与数据均存在。
- 用户 2026-12-22 确认：**A + B 都做**，并**先把最新固件烧到设备再复现**。
- 设备已烧录工作区最新固件；`list` 返回 `cli_server`、`auto_start`、
  `antigravity_3p_*` 字段；NVS 配置保留。
- 用户报告：`login --provider antigravity` 下发凭据一直失败，终端停在
  「等待设备响应超时……已发送 N 次」。用户自述熟悉串口下发实现，并认为自己烧的是
  当前工作区最新固件、在 Linux 上运行 CLI。
- 下一步：真实 login 已由用户验证成功；用户已授权与其余未提交改动一起提交、推送
  `origin/main`（不建分支/PR），交付执行中。

## 已确认的用户说明

- 触发命令：`login --provider antigravity`。
- 实际错误：`等待设备响应超时……已发送 N 次`（OAuth 已完成，串口等不到设备回包）。
- 熟悉程度：熟悉实现，直接讲根因。

## 现场与证据（2026-12-22）

- 设备 `/dev/ttyACM0` 可枚举，`list` 正常时能返回；`antigravity_needs_login` 与
  `antigravity_pending` 为 true，显示「登录失效」。
- 但设备回传里没有 `cli_server`、`auto_start`、`antigravity_3p_*` 字段。这些字段是
  当前工作区未提交固件才有的，因此设备实际运行的**不是**工作区最新固件（更接近
  HEAD `1d2967c` 的 `67d27a6` 固件）。需要向用户确认烧录情况。
- 复现/观测：
  - 用无效字段的大载荷 `antigravity_login` 请求测试串口链路：408 B 的第一次请求在
    15 秒内无响应而超时，随后 900～3000 B 的请求都能得到「Antigravity 登录字段无效」
    的明确回复（没有改写设备凭据）。
  - 向设备发送 `fetchNow` 后立刻查询 `status`，前两次响应耗时约 11.2 秒；设备在做
    网络抓取时串口命令被明显推迟。
  - 并发/高频探测会让串口收发出现长尾，不作为产品结论。
- 代码路径：
  - `cli/src/cli.ts` 的 `loginDevice` / `updateDevice` / `simpleCommand` 都固定用
    `20_000 ms` 的 `requestDevice` 超时；`requestDevice` 每秒重发一次请求，直到收到
    匹配 `request_id` 的响应或 20 秒超时。
  - 固件 `loop()` 先 `processSerial()`，随后 `refreshSources()` 同步执行 WiFi 重连
    （最长 15 秒）和逐来源 HTTP 请求（各来源连接/读取超时合计可超过 20 秒）；这些
    阻塞期间不处理串口。
  - 当前工作区未提交固件新增的自动开始 `postCliServer` 等待最长约 210 秒/目标，
    等待循环也没有调用 `processSerial()`；README 已写明 CLI 20 秒超时会先报错。
  - `serial-link.ts` 的进度提示从第 2 次发送起无条件显示「发送失败，正在自动重试，
    当前第 N 轮」，实际上多数是「在等设备响应」而非写入失败，容易让人误判。

## 已确认的修复范围与验收清单（2026-12-22）

用户确认 A + B，先烧最新固件再复现。实现与验证以以下可观察结果为准：

| # | 预期来源 | 条件 | 可观察结果 | 验证方式 |
| --- | --- | --- | --- | --- |
| A1 | 本次修复 | CLI 串口等待超过旧的 20 秒 | `login` / `update` / `list` 仍等待设备，不提前报超时 | CLI 超时常量测试 + 真机模拟阻塞 |
| A2 | 本次修复 | 设备暂时不响应（模拟主循环阻塞 35 秒） | 新 CLI `list` 约 35 秒后成功；旧 20 秒等待会失败 | 真机临时测试固件 + CLI |
| A3 | 本次修复 | 进度条显示等待阶段 | 不再把「尚未收到响应」写成「发送失败」 | 单测 + 文案检查 |
| B1 | 本次修复 | 自动开始等待服务器 45 秒 | 等待期间 `list` 仍能很快得到响应 | 真机假 CLI 服务器 + 临时测试触发 |
| B2 | 本次修复 | 自动开始等待期间通过串口改配置 | 命令立即生效，旧自动开始结果不写回 | 真机测试 |
| B3 | 本次修复 | WiFi 重连等待 | 等待循环继续处理串口 | 代码审查；真机不容易稳定构造，列为未验证 |
| R1 | 必须保留 | 现有 OAuth/串口/自动开始状态机 | 既有 CLI 与固件测试通过，`list` 正常 | 既有测试 + 真机 |

修复范围：`cli/src/cli.ts`、`cli/src/serial-link.ts`、对应测试、`README.md` 的 CLI
超时说明；`firmware/src/main.cpp` 的等待循环与自动开始状态重置序号；相关文档。
不包含把 HTTPClient 抓取整体改成非阻塞，也不包含设备端串口并发任务。

## 已确认的修复方向（决策记录）

- A（CLI 侧）：把串口命令等待时间提高到覆盖设备阻塞，并把重试文案改成等待设备响应。
- B（固件侧）：在 WiFi 重连、自动开始 HTTP 等待等阻塞循环中继续处理串口命令。
- C：A + B 都做。用户选择 C。

## 实现与目标验证（2026-12-22，阶段 2）

- CLI（A）：
  - `cli/src/serial-link.ts` 导出 `DEVICE_COMMAND_TIMEOUT_MS = 300_000` 并作为
    `requestDevice()` 的默认超时；`cli/src/cli.ts` 的五个 `update`/`login`/`list`/
    `fetchNow`/`erase` 调用点不再显式传旧超时。
  - `sendAttemptNote()` 把第 2 次发送起改为「设备尚未响应，第 N 次发送（可能在刷新
    网络数据）」；`sendRetryDelayMs()` 把重发改成 1/2/4/5 秒上限的指数退避；
    `requestTimeoutMessage()` 统一超时文案；`writeFramed()`/`write()` 接受取消谓词，
    收到响应后不再写剩余分块、不再对已关闭端口等待 drain；`finish()` 清理 data/close
    监听但保留 `onError` 消费关闭期间的迟到错误，并监听串口 `close` 立即失败；
    `requestDeviceOnPort()` 作为测试注入端口。
  - `cli/tests/serial-link.test.ts` 覆盖提示文案、退避序列、300 秒下限、超时文案、
    分块取消、请求级大帧中途响应/迟到错误/意外断开/超时关闭，以及“响应到达时仍在途
    的分块”与监听器清理；`cd cli && pnpm typecheck` 成功，`pnpm test` 58 个用例通过。
  - 根 README 与 `firmware/README.md` 更新了每请求 300 秒、login 最坏两次请求、
    自动开始/重连等待期间继续处理串口的说明。
- 固件（B）：
  - `firmware/src/main.cpp` 在 `connectWiFi()` 的 15 秒重连等待（按 5 毫秒节奏）和
    `postCliServer()` 的 210 秒等待循环中调用 `processSerial()`。
  - 自动开始状态分开维护 `autoStartResetSeq`（状态被重置）与 `autoStartCancelSeq`
    （请求因 configure/ChatGPT login 的 WiFi.disconnect 被取消但仍可恢复）；等待返回
    后由 `quota::autoStartCommitDecision()`（reset 优先）决定丢弃、回滚取消或提交。
  - 取消时用 `quota::applyAutoStartCancel()` 恢复发送前的观察历史，并设置
    `preserveCooldownAfterCancel` 保住 300 秒发送冷却；后续 active 观察只能清失败，
    不能提前清这次冷却。
  - `configGeneration` 在 configure/login/erase 成功时递增；`connectWiFi()` 与
    `refreshSources()` 在等待/各来源结束后检查代次，变化就停止旧批次；主循环在代次
    变化时跳过 `syncOverallState()`/`drawScreen()`，避免覆盖 configure/erase 已设的 UI
    状态；三个 OAuth 刷新入口补 `configured()` 防御检查。
  - `evaluateAutoStartForSource()` 在开始下一目标前检查代次；`firstRowForAutoStartTarget()`
    统一行号查询，失败行等待返回后重新计算。
  - 串口入口改用 `serial_json::parseCompleteLine()`：拒绝 JSON 对象后的非空白尾随
    内容，避免残留的完整旧对象与下一帧拼接后只解析旧命令；新增 `test_serial_json`。
  - `PLATFORMIO_CORE_DIR="$PWD/.pio-core" .venv/bin/pio run -d firmware -e esp32c3_supermini`
    构建成功（RAM 13.0%、Flash 83.0%）；`pio test -d firmware -e protocol_native`
    165 个用例全部通过（含取消回滚、失败重试取消保冷却、真实结果清标记、提交优先级、
    严格 JSON 行解析用例）。
- 真机 E2E（使用**临时**调试固件，仅用于构造可控阻塞；测试钩子已移除并重新烧录生产版）：
  - 第 1 轮修复后的代码上重跑：
    - 设备指向本机假 CLI 服务器（`http://192.168.50.143:8787`，单次 `/warmup` 延迟
      45 秒），用临时命令触发自动开始。等待期间执行 `list`：**1.462 秒**返回，证明
      210 秒等待期间串口仍被处理；假服务器日志确认收到
      `POST /warmup {"target":"chatgpt","window":"7d"}`。
    - 同一等待期间执行等价的 `update --rows`：**1.460 秒**返回，随后 `list` 显示
      `cli_server` 仍为原值、`auto_start.chatgpt.failed=false`；确认 configure 引起的
      WiFi 断连只取消等待，不会被写成初始化失败。
    - 用临时命令让主循环无串口处理地阻塞 35 秒：新 CLI `list` **35.515 秒**后成功；
      此前的旧 20 秒等待在同一场景 **20.256 秒**报超时（同一测试固件路径）。
  - 更早一轮（同一固件实现，尚未加入 configure 取消保护时）还用 `update --cli-server ""`
    验证过等待中修改 CLI 服务器地址会取消等待且不写回旧结果（**1.532 秒**返回）。
  - 审查修复后再次用临时调试固件做多目标取消验证：`rows` 临时设为
    `antigravity:7d@3m,antigravity:3p-7d@3m,chatgpt:7d@3m`，触发 Antigravity 自动开始；
    等待期间重发同一 `rows`，`update` 约 3.5 秒返回。`list` 显示
    `antigravity-gemini failed=false、retry_in_seconds=295`，
    `antigravity-3p failed=false、retry_in_seconds=0`；假服务器只收到一次
    `POST /warmup {"target":"antigravity-gemini","window":"7d"}`，第二个目标未被写入
    失败状态（对应第 1 轮严重问题 1/建议 3）。
  - 审查修复后验证退避：主循环无串口处理阻塞 35 秒时，20 秒超时请求在 **20.258 秒**
    失败，报告 `已发送：6 次`（旧的 1 秒固定重发会是约 20 次）；之后恢复查询正常。
  - 第 2 轮修复后（最终代码，临时调试固件）再次验证：
    - `rows` 临时设为 `antigravity:7d@3m,antigravity:3p-7d@3m,chatgpt:7d@3m`；自动开始
      等待期间只发送 `test_bump_config` 模拟“无关登录改变配置代次”：假服务器只收到
      一次 `antigravity-gemini` POST，随后 `list` 显示 gemini 为成功冷却
      （`retry_in_seconds` 约 288）、`antigravity-3p` 未启动（`retry_in_seconds=0`、
      `failed=false`）。对应第 2 轮建议 4。
    - 同一双目标场景等待期间重发 `update --rows`：`update` 约 **3.5 秒**返回；假服务器
      只收到一次 `antigravity-gemini` POST；`list` 显示 gemini `failed=false`、
      `retry_in_seconds` 约 293，`antigravity-3p` 未启动且 `failed=false`。对应第 1 轮
      严重 1、第 2 轮建议 4 的最终代码回归。
    - 为避免 CLI 重发现在成测试钩子的重复触发，调试固件把测试钩子也加入成功 mutation
      的 request_id 应答缓存；生产代码不包含这些命令。
  - 第 4 轮严格 JSON 解析修复后（最终源码 `7bc0890c…`）：真机发送两个拼接的
    `status` JSON 行得到 **0 个回应**；随后单独发送一个合法 `status` 正常回应；最终
    CLI `list` 正常。多目标/取消 E2E 是在 `9883efd…` 的调试固件上完成；`7bc0890c…`
    只改了串口 JSON 入口解析及测试，没有改动自动开始状态机。
  - 验证后恢复最终生产版 `firmware/src/main.cpp`（sha256
    `7bc0890c02cfad316212f49befb4565f2693e49c9ec6b12dfe08fb24963b8b91`，这是
    **源文件摘要，不是固件二进制摘要**），重新构建并烧录；
    `grep -c "TEMP TEST HOOKS\|test_block\|test_autostart\|test_bump"` 为 0。设备上
    调用 `test_block` 返回「未知命令」，确认测试钩子已消失。设备配置恢复为：`rows`
    仍为 `antigravity:7d@3m,chatgpt:7d@3m,deepseek@50s,openrouter@50s`、
    `cli_server` 为空、`auto_start` 全部初始状态。
- 未验证/限制：
  - 本环境 agent 没有执行真实 Google OAuth；用户 2026-12-22 在本机运行
    `login --provider antigravity` 成功，设备 `antigravity_needs_login=false` 且抓到
    Antigravity 3p 数据，端到端凭据写入由用户实测确认。
  - WiFi 重连期间处理串口只在代码路径上补齐（等待序列已从 100 ms 改为 5 ms），未在
    真机上构造 15 秒重连并用 900～3000 B 的大帧验证；大凭据在重连期间的完整性仍待真机
    确认。
  - 普通 HTTP 抓取期间仍会阻塞串口；本次只通过加长 CLI 超时和自动开始/重连等待的
    串口处理来规避，没有把全部 HTTPClient 抓取改成非阻塞。README 已注明单次请求仍
    可能超时。
  - 自动开始的真实触发条件（7d 窗口缺失/过期/滚动未开始）未在真机上自然触发；E2E 用
    临时命令强制进入同一 `evaluateAutoStartForSource` / `postCliServer` 路径。`erase`、
    Claude/Antigravity login 在等待期间的 E2E 未做，只走代码审查。
  - 第 2 轮“失败重试取消保冷却”和真实结果清标记已有纯函数单测；CLI 已有请求级
    fake port 测试（大帧中途响应、在途块响应/不 drain、迟到关闭错误、意外断开、
    超时关闭、监听器清理），但完整 fake clock 调度测试未建立。
  - 分块取消可能让设备保留一个不完整 JSON 行；新增严格解析后，下一帧拼接进来的
    非空白尾随内容会被拒绝，仍需下一次同一 request_id 重试恢复。未额外发送换行
    分隔符，以避免“已超时但只差换行”的旧命令被意外执行；真机已验证拼接行被拒、
    合法行正常，但完整的“取消瞬间留下半帧 → 下一次重试”时序未做真机记录。

## 环境和进程

- 2026-12-22 20:05 执行前并行检查：`list_agents` 只有 lead 一个 agent；工作区
  无其他 agent 正在改动，最近 2 小时只有本任务文件变化。
- 本机没有运行项目自身的前端/后端；只通过 `node --import tsx cli/src/cli.ts` 直接
  访问 `/dev/ttyACM0`。
- agent 没有修改设备凭据，也没有调用真实 OAuth；真机测试只使用无效/临时载荷和本地
  假 CLI 服务器，测试后设备配置与最新固件已恢复。真实 Google OAuth 由用户随后在本机
  自行完成并确认成功。
- alint：2026-12-22 对 `cli/src/cli.ts`、`firmware/src/main.cpp`、`README.md` 执行
  `alint config inspect <文件>`，`rules:` 均为空，按规则视为仓库没有适用规则并跳过
  `alint --dirty`；不把它当作审查证据。

## 阶段 2 审查记录（2026-12-22）

- 代码基线：HEAD `1d2967c` + 上一任务未提交改动 + 本次 bugfix。审查对象为本次 A/B
  改动及其与现有代码交互；上一任务改动已在 `docs/tasks/2026-12-aliases-merged-balance-3p.md`
  单独审查 8 轮，不重复计入本轮新意见。
- 第 1 轮：DeepSeek 系列 subagent `review-1`（与主 agent 相同系列/模型），只读，
  2026-12-22 20:06 启动，报告 1 个严重问题 + 5 个改进建议。
  - 严重 1：多目标自动开始等待被配置取消后，循环继续处理下一个目标，会把断网造成的
    失败写回。**属实，已修**：`evaluateAutoStartForSource()` 在 reset/cancel 序号变化时
    直接 `return`，不再继续同来源目标。
  - 建议 2：`refreshSources()`/`connectWiFi()` 不知道配置代次变化，可能继续用旧 due、
    旧凭据收尾并覆盖 configure/erase 的 UI 状态。**属实，已修**：新增
    `configGeneration`；configure/login/erase 成功时递增；`connectWiFi()` 和
    `refreshSources()` 在等待返回及各来源完成后检查代次，变化就停止本轮；主循环在
    代次变化时跳过 `syncOverallState()`/`drawScreen()`；三个 OAuth 刷新入口补
    `configured()` 防御检查。
  - 建议 3：取消等待会保留 `advanceAutoStart()` 提前提交的观察历史，滚动触发可能永久
    丢失，且可能立刻重发。**属实，已修**：发送前保存状态，取消时用新增的
    `quota::applyAutoStartCancel()` 回滚观察历史并留下 5 分钟发送冷却/awaiting 状态，
    不写成失败；`firmware/test/test_auto_start` 新增用例覆盖“取消后滚动 reset 在冷却
    到期仍会重试”。
  - 建议 4：300 秒下每秒重发会放大串口积压。**已修 CLI 侧**：`requestDevice()` 改为
    1/2/4/5 秒上限的指数退避（`sendRetryDelayMs`），仍复用同一 request_id；未做固件
    只读请求的应答去重（像缓存成功应答那样只省 JSON 生成、仍会发送多份；直接抑制
    应答又可能在首份应答丢失时永远等不到；本轮用退避收紧来源，保留既有 mutation
    防重放）。
  - 建议 5：README “最多 300 秒” 口径不准确。**已修**：改为每个串口请求最多 300 秒，
    `login` 可能需要两次（status + 凭据），`fetchNow`/`erase` 同样使用该上限，并注明
    普通 HTTP 抓取仍可能超时。
  - 建议 6：B 缺少自动化测试。**部分处理**：新增自动开始取消回滚单测、CLI 退避/超时
    文案单测；main.cpp 内的重入/配置代次/多目标/erase 仍无原生编译覆盖，靠真机 E2E
    与后续审查覆盖，未验证项保留。
  - alint：本轮仍无适用规则，跳过。
- 第 2 轮：ChatGPT Astra 系列 subagent `review-2`（`cliproxyapi/gpt-6.3-astra`，只读）。
  `reasoning_effort: medium` 被 provider 拒绝且该模型未广告 reasoning efforts，改用
  模型默认值；仍是不同系列审查，缺口记录在此。报告 1 个严重问题 + 5 个改进建议。
  - 严重 1：失败重试被取消后恢复 `failed=true`，随后 active 观察会因 `hadFailure`
    提前清掉取消留下的发送冷却，可能 300 秒内重复 warmup。**属实，已修**：
    `AutoStartRuntimeState` 新增 `preserveCooldownAfterCancel`；取消时置 true，
    active 分支只在非取消冷却时清冷却；`applyAutoStartSend()` 重置该标志。新增单测
    覆盖 `failed → 重试取消 → active → 冷却内 kWait → 到期 kSend`。
  - 建议 2：WiFi 重连循环每 100 ms 才处理串口，大凭据帧理论上可能积压。**已改**：
    `connectWiFi()` 等待改为每 5 ms 处理一次（与主循环一致）；真机未构造 15 秒重连
    并用大帧验证，保留为未验证项。
  - 建议 3：响应在分块之间到达后，`writeFramed()` 仍可能继续写剩余块。**属实，已修**：
    增加取消谓词并在每块前后检查，`requestDevice()` 传入 `() => settled`；新增 fake
    port 单测验证取消后不再写、进度不再更新。
  - 建议 4：与当前目标无关的登录改变配置代次后，`evaluateAutoStartForSource()` 仍可能
    启动同来源第二个 warmup。**已采用更严格的预期**：循环顶部检查 `configGeneration`，
    变化就停止旧批次（已提交的当前目标结果保留）。
  - 建议 5：测试仍偏辅助函数。**部分处理**：新增失败重试取消保冷却、提交优先级
    （reset 优先于 cancel）、writeFramed 取消单测；fake clock + fake port 的完整
    requestDevice 调度测试、main.cpp 的 WiFi/erase E2E 仍缺失，列为未验证项。
  - 建议 6：任务记录里的超时常量位置、测试描述和 SHA 含义不准确。**已修**：常量
    改记为 `serial-link.ts` 导出并作为默认值；补充真实测试描述；SHA-256 明确是
    `main.cpp` 源文件摘要而不是固件二进制摘要。
  - alint：本轮仍无适用规则，跳过。
- 第 3 轮：ChatGPT Astra 系列 subagent `review-3`（沿用 `cliproxyapi/gpt-6.3-astra`，
  只读；模型无 reasoning effort 选项，用默认值）。报告 1 个严重问题 + 4 个改进建议。
  - 严重 1：CLI 收到有效响应后关闭串口，可能取消在途写入并迟到发出 `error` 事件；
    原实现已在 `finish()` 移除 `onError`，导致未捕获异常。**属实，已修**：`finish()`
    保留 `onError` 以消费关闭期间的迟到错误；增加 `onClose` 监听，串口意外断开时立即
    以「串口 ... 已断开」失败，不再等到 300 秒超时；新增 `requestDeviceOnPort()` 测试
    注入点，以及请求级测试覆盖大帧中途响应、关闭时迟到错误、意外断开、超时只关闭一次。
  - 建议 2：意外断开未监听。**已修**（同上 `onClose`）。
  - 建议 3：分块取消可能留下半帧，下一次重发才恢复。**接受为已知行为**：不额外发送
    换行分隔符，避免让“已超时但只差换行”的旧命令意外执行；依赖同一 request_id 重试
    恢复，作为未验证/限制保留。
  - 建议 4：补请求级 fake port 测试与状态机断言。**已补**：57 个 CLI 用例；固件
    158 个用例，新增真实结果（成功/失败）清除取消标记与 pending 的断言。
  - 建议 5：任务记录顶部阶段描述与正文不一致。**已修**。
  - alint：本轮仍无适用规则，跳过。
- 第 4 轮：ChatGPT Astra 系列 subagent `review-4`（`cliproxyapi/gpt-6.3-astra`，只读；
  模型无 reasoning effort 选项，用默认值）。**无严重问题**，3 个改进建议。
  - 建议 1：`write()` 成功回调到 `drain()` 之间可能已 settled/关闭，仍会调用 drain。
    **已修**：`write()` 接收取消谓词，回调后已取消就直接 resolve，不调用 drain；新增
    请求级测试断言在途块取消后 `drains=1`。
  - 建议 2：fake port 测试的写入/排空都是同步完成，未真正构造在途写入；意外断开用例
    应在 emit close 前置 `isOpen=false`。**已修/加强**：新增“响应到达时第二块写仍在
    途”的测试（hold write 回调、检查只写两块、只 drain 一次、data/close 监听器清空、
    error 监听保留）；意外断开测试改为先置 `isOpen=false`。
  - 建议 3：分块取消可能留下半帧，且已确认 cJSON 会接受“完整对象 + 尾随对象”。
    **已修**：新增 `firmware/src/serial_json.h` 的 `parseCompleteLine()`，用
    `cJSON_ParseWithLengthOpts` 检查解析结束位置，拒绝非空白尾随内容；`main.cpp` 的
    串口入口改用它；新增 `test_serial_json` 5 个用例。真机发送两个拼接的 status JSON
    得到 0 个回应，随后单独发送的合法 status 正常回应。半帧恢复仍依赖下一次重试。
  - alint：本轮仍无适用规则，跳过。
- 第 5 轮：ChatGPT Astra 系列 subagent `review-5`（`cliproxyapi/gpt-6.3-astra`，只读；
  无 reasoning effort 选项，用默认值）。**无严重问题**，3 个非阻断建议。
  - 建议 1：串口一行超过 64 KiB 时当前清空后立即重新收集，可能接受超长行里的合法
    后缀；这是既有接收层行为，不是本轮严格解析引入。**未改，记为后续建议**：可增加
    `discardUntilNewline` 状态并在超长行后丢到下一个换行；本轮不做。
  - 建议 2：在途写测试可再补“关闭回调之后才释放写入回调/error”和“在途写期间超时”
    分支。**已记录为测试缺口**；现有在途测试已验证取消后不 drain、不写第三块和监听器
    清理，不阻断交付。
  - 建议 3：严格 JSON 测试可补无 NUL 缓冲区、纯空白、嵌入 NUL 等边界，并澄清“单个
    完整 JSON 值”而非“对象”的注释。**已修**：`serial_json.h` 注释改为单个完整
    JSON 值；`test_serial_json` 新增无 NUL、纯空白和嵌入 NUL 用例（固件原生测试
    165 项）。
  - 结论：可交付修复；后续用户在本机实际运行 `login --provider antigravity` 成功，
    真实登录验证缺口已关闭。
