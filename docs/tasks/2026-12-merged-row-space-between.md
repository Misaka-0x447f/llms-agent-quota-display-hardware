# 任务记录：合并余额行 ds/or 两侧 space-between

## 当前阶段与下一步

- 阶段 3（实施、验证、审查）完成；第 1、2 轮审查均无严重问题。用户 2026-12-22
  确认最终屏幕观感并授权当前全部未提交改动一起提交、推送 `origin/main`（不建分支/PR）。
- 用户 2026-12-22 在设备配置好合并余额行后要求：
  「ds 和 or 这个，需要保证 ds 的数字和 or 之间 space-between」。

## 背景与比较对象

- 合并余额行 `deepseek+openrouter` 来自[上一任务记录](2026-12-aliases-merged-balance-3p.md)：
  固件/电脑端渲染共用 `firmware/src/balance_render.h` 的 `drawMergedRow()`，显示
  `ds  123.45 or  45.67`。
- 修改前实现把两侧从左到右连续画：`kSideGap = 4` 固定为两侧间隔，之后剩余宽度留在
  右边，没有 space-between。
- 修改前基线（电脑端渲染实际帧）：
  - `/tmp/rows-before/17-merged-normal.pbm`，放大图 `.shots/2026-12-merged-row-before.png`。
  - 17 号正常帧的白色像素范围为 x=0～107，右侧空 20 px；18/19/20 号帧右边界分别为
    112/79/124。基线图只用于说明当前偏差，不提交到 git。
  - 修改前源码：`firmware/src/balance_render.h` 的 `drawMergedRow()`、`chooseLayout()`。

## 预期行为

- 合并余额行的左侧 `ds + 金额` 组贴左边缘（x=0），右侧 `or + 金额` 组贴右边缘
  后再按用户后续要求整体右移 1px（`kRowWidth - width + kMergedRightGroupShift`，
  屏幕最右一列裁掉）；中间间隔随剩余宽度变化（space-between）。
- 两侧之间的最小间隔仍保留 `kMergedMinSideGap`（4 px）；放不下时继续按现有规则逐级
  缩小字体。
- 缺失、陈旧（`*`）、长金额、四行混排等既有场景保持可读、不重叠。
- 命令行的 `deepseek+openrouter` 行配置与数据获取逻辑不变。

## 验收方法

| # | 条件 | 预期 | 验证 |
| --- | --- | --- | --- |
| 1 | 合并行正常 `123.45 / 45.67` | `ds` 组贴左，`or` 组贴右，右侧像素到 x=127 附近 | 电脑端渲染 + 像素范围检查 |
| 2 | 两侧都较短 | 中间空白增大，不出现右侧大片留白 | 上述帧 + 视觉效果 |
| 3 | `*`、`--`、长金额、四行混排 | 仍不重叠且右侧贴边，字体回退正常 | 18～20 号及 16 号帧 |
| 4 | 其他行/4 行布局 | 不改变窗口行和行间距 | 既有帧 + 固件测试 |
| 5 | 设备 | 烧录后屏幕显示 space-between，行配置不变 | 真机用户确认（已回读 rows；屏幕待用户确认） |

## 环境和进程

- 2026-12-22 执行前并发检查：`list_agents` 只有 lead 正在运行；前几个审查 subagent
  均 inactive，没有其他 agent 改动本仓库。
- 本机设备 `/dev/ttyACM0` 已连接并运行上一轮最终固件；当前设备 rows 为
  `antigravity:7d@3m,antigravity:3p-7d@3m,chatgpt:7d@3m,deepseek+openrouter@50s`。
- 无真实凭据读取；渲染基线只含余额数字。

## 实现与验证结果（2026-12-22）

- `firmware/src/balance_render.h`：`drawMergedRow()` 左侧从 x=0 开始，右侧起点由
  `firmware/src/row_view.h` 的 `mergedSecondSideX()` 计算（`kRowWidth - secondWidth
  + kMergedRightGroupShift`，用户看到 space-between 结果后要求 or 组整体再右移
  1px）；若右侧起点会小于 `firstWidth + kMergedMinSideGap`，退回最小间隔。
  `chooseLayout()` 复用 `sideWidth()`，`drawSide()` 的标签/星号各测量一次；字体回退表
  未改。
- 1px 右移的可见效果：屏幕共 128 列（x=0..127），右侧组最右边原本已到 x=127；
  再右移 1px 后，最后一个字形的最右一列像素落到屏幕外被裁掉，帧的可见右边界仍是
  x=127。这是按用户要求保留的取舍，任务记录中如实说明。
- 文档：根 `README.md` 和 `firmware/README.md` 补充左右两组贴边、剩余宽度
  space-between 的描述。
- 验证（电脑端实际渲染 `scripts/render_rows_host.cpp`）：
  - 修改前：17 号正常帧黑色像素范围 x=0..107；18/19/20 号右边界为 112/79/124。
  - 修改后：17～20 号帧右侧黑色像素可见边界都到 **x=127**、左侧仍从 x=0 开始；
    按用户后续要求再右移 1px 后最右一列被裁切（可见边界保持不变）。18 号陈旧
    `*`、19 号缺失 `--`、20 号长金额均未重叠；16 号四行混排像素范围与修改前一致
    （0..127，4..57）。
  - 放大图：`.shots/2026-12-merged-row-before.png`（17 号）、
    `.shots/2026-12-merged-row-after.png`（17 号）、
    `.shots/2026-12-merged-row-after-long.png`（20 号）。
  - 文件位置：`/tmp/rows-before/`、`/tmp/rows-plain/`、`/tmp/rows-round2/`（临时帧；
    后两者 20 帧逐字节一致）。
- 自动化：`PLATFORMIO_CORE_DIR="$PWD/.pio-core" .venv/bin/pio test -d firmware
  -e protocol_native` 168 个用例通过（其中 3p C 徽标/plain 的新用例见另一任务记录）；
  `pio run -d firmware -e esp32c3_supermini` 构建并烧录成功。`list` 回读确认设备
  rows 仍为 `antigravity:7d@3m,antigravity:3p-7d@3m,chatgpt:7d@3m,deepseek+openrouter@50s`。
- 代码审查：第 1、2 轮均已完成，详见下方两节；第 2 轮无严重问题。
- alint：对 `firmware/src/row_config.h`、`firmware/src/window_render.h`、`README.md`
  执行 `alint config inspect`，`rules` 均为空；仓库没有适用规则，按规则跳过
  `alint --dirty`，不视为本轮缺口。
- 未验证：真机屏幕观感由用户最终确认；固件自动化测试不直接覆盖 U8g2 布局，只由
  电脑端渲染和像素范围检查兜底。

## 第 1 轮审查记录（2026-12-22，DeepSeek 同系列）

- 结论：无严重问题；确认最终无外框 C、space-between 和 or 右移 1px 符合要求。
- 意见与处置：
  1. `row_config.h` 的旧注释仍写 3p 半反色；已改为无外框白色 C，并把
     `windowBadgeLetter` 的职责写清。
  2. 缺少 plain 样式和合并行几何的自动化断言；已抽出纯函数
     `windowBadgePlain()`、`mergedSecondSideX()` 和
     `kMergedMinSideGap`/`kMergedRightGroupShift`，新增
     `window_badge_plain_only_for_antigravity_three_party`、
     `merged_side_x_keeps_space_between_and_right_shift` 两个用例；固件测试 168 项通过。
  3. `balance_render.h` 的 `+1` 注释未记录用户决定；位置计算移到 `row_view.h` 的
     `mergedSecondSideX()`/`kMergedRightGroupShift`，注释明确写了用户要求及最右
     一列裁切，避免被当成 off-by-one。
  4. `chooseLayout()`、`sideWidth()`、`drawSide()` 重复拼接宽度；`chooseLayout()`
     改用 `sideWidth()`，`drawSide()` 只测量一次标签/星号，输出帧与重构前逐字节一致。
  5. `README.md:33` 仍是旧的紧凑示例；已改为“一行左右两端显示 ds 金额和 or 金额”。
- 审查覆盖的是重构前的最终视觉代码；随后为上述意见做的纯函数/注释/测试重构已用
  `/tmp/rows-round2` 与 `/tmp/rows-plain` 逐帧比对，9 个代表帧字节完全一致。第 2 轮
  审查将覆盖重构后的最终代码。
- 未关闭的已知限制：像素级渲染仍由电脑端 `render_rows_host` 人工查看，没有新增
  host 像素断言；`balance_render.h`/`row_config.h` 相关部分尚未纳入 git 跟踪，审查
  基线来自当前工作区和临时帧。

## 第 2 轮审查记录（2026-12-22）

- 调用：
  - `review-layout-2-deepseek`：`deepseek-account/deepseek-flash`（与主 agent 同系列），运行了
    `pio test -d firmware -e protocol_native`（168/168 通过）、固件构建、电脑端重渲染和
    20 帧逐字节比对。
  - `review-layout-2-astra`：`cliproxyapi/gpt-6.3-astra`（不同系列）。该端点未声明推理
    effort，首次指定 `medium` 被拒（“does not support reasoning effort medium”），
    改用该模型默认 effort 重试；它只做静态审查和已有帧检查，未运行 pio（避免共享
    `.pio` 并发写入）。
- 结论：双方均无严重问题。Astra 明确 +1 右移和最右一列裁切符合用户要求，不是
  off-by-one；DeepSeek 对 `mergedSecondSideX()` 做了 `[0,200]×[0,200]` 宽度扫描，
  所有组合 `secondX - firstWidth >= 4`，无重叠；20/20 帧与重构前一致。
- 意见与处置：
  1. DeepSeek 指出 `chooseLayout()` 的放不下判断仍是 `4 + w1 + w2 <= 128`，没有把
     用户要求的 +1 纳入；`w1 + w2 = 125` 时本可放下但会提前缩一档字体（20 号长金额帧
     实际选到 5×8 标签）。这是既有逻辑，不影响当前 space-between/最小间隔/裁切目标；
     为不改变用户已确认的视觉，本轮**不修改**字体选择条件，作为已知行为记录。当前
     正常选中布局的两侧实际最小间隔为 5px，只有最低档兜底才会用满 4px。
  2. 两名审查者都建议补 host 像素断言（覆盖 `drawMergedRow()` 是否实际使用
     `mergedSecondSideX()`、plain 分支和 `main` 到 `WindowRowData` 的接线）。本轮
     未新增；现有自动化覆盖纯函数与条件，像素级仍由 `render_rows_host` 人工检查。
     这是已知的后续测试改进项，不影响当前视觉结论。
  3. 任务记录顶部状态、预期行为和旧常量名已同步为最终实现。
- alint：`alint config inspect firmware/src/row_config.h firmware/src/window_render.h
  README.md` 的 `rules` 均为空，跳过 `alint --dirty`。
- 截图审计：已统一读取本任务 `.shots` 下 6 张前后帧，只含余额/百分比/徽标，不含
  token、key、cookie 等凭据。
- 最终验证：`pio test` 168/168；固件构建成功；设备已烧录最新固件，`list` 回读
  rows 仍为 `antigravity:7d@3m,antigravity:3p-7d@3m,chatgpt:7d@3m,deepseek+openrouter@50s`。
- 结论：两轮审查完成，无阻塞问题；用户 2026-12-22 确认屏幕观感并授权将当前全部
  未提交改动作为一批提交、推送 `origin/main`。
