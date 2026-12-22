#include <unity.h>
#include <initializer_list>
#include "../../src/row_config.h"

using quota::RowSource;
using quota::WindowKind;

void setUp() {}
void tearDown() {}

// 默认配置：ChatGPT 7 天、DeepSeek、OpenRouter，顺序即行序。
void default_rows_parse_in_order() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  TEST_ASSERT_TRUE(quota::parseRows(quota::kDefaultRows, strlen(quota::kDefaultRows), rows, count));
  TEST_ASSERT_EQUAL_UINT32(3, count);
  TEST_ASSERT_TRUE(rows[0].source == RowSource::kChatgpt);
  TEST_ASSERT_TRUE(rows[0].window == WindowKind::kSevenDay);
  TEST_ASSERT_TRUE(rows[1].source == RowSource::kDeepseek);
  TEST_ASSERT_TRUE(rows[2].source == RowSource::kOpenrouter);
}

void window_suffix_and_whitespace_are_accepted() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  const char* text = "  chatgpt:5h , claude:7d ";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_EQUAL_UINT32(2, count);
  TEST_ASSERT_TRUE(rows[0].source == RowSource::kChatgpt);
  TEST_ASSERT_TRUE(rows[0].window == WindowKind::kFiveHour);
  TEST_ASSERT_TRUE(rows[1].source == RowSource::kClaude);
  TEST_ASSERT_TRUE(rows[1].window == WindowKind::kSevenDay);

  // 同一来源可以占两行，窗口不同。
  const char* both = "chatgpt:5h,chatgpt:7d";
  TEST_ASSERT_TRUE(quota::parseRows(both, strlen(both), rows, count));
  TEST_ASSERT_EQUAL_UINT32(2, count);
  TEST_ASSERT_TRUE(rows[0].window == WindowKind::kFiveHour);
  TEST_ASSERT_TRUE(rows[1].window == WindowKind::kSevenDay);
}

void malformed_rows_are_rejected_whole() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 7;
  const char* invalid[] = {
      "", ",", "chatgpt,", ",chatgpt", "chatgpt,,deepseek", "chatgpt:",
      "chatgpt:1d", "chatgpt:7", "chatgpt:7d:5h", "deepseek:7d",
      "openrouter:5h", "CHATGPT", "chat gpt", "unknown",
      // 最多 4 行，5 项仍然拒绝。
      "chatgpt:7d,deepseek,openrouter,claude,claude",
  };
  for (const char* text : invalid) {
    count = 7;
    TEST_ASSERT_FALSE(quota::parseRows(text, strlen(text), rows, count));
    TEST_ASSERT_EQUAL_UINT32(0, count);  // 全有或全无
  }
}

void rows_format_back_to_canonical_text() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  TEST_ASSERT_TRUE(quota::parseRows(quota::kDefaultRows, strlen(quota::kDefaultRows), rows, count));
  char out[64];
  TEST_ASSERT_TRUE(quota::formatRows(rows, count, out, sizeof(out)));
  TEST_ASSERT_EQUAL_STRING("chatgpt:7d@10m,deepseek@50s,openrouter@50s", out);

  const char* five = "claude:5h,chatgpt:5h";
  TEST_ASSERT_TRUE(quota::parseRows(five, strlen(five), rows, count));
  TEST_ASSERT_TRUE(quota::formatRows(rows, count, out, sizeof(out)));
  TEST_ASSERT_EQUAL_STRING("claude:5h@10m,chatgpt:5h@10m", out);

  // 缓冲区不够时返回 false，且不留半截配置。
  TEST_ASSERT_FALSE(quota::formatRows(rows, count, out, 8));
  TEST_ASSERT_EQUAL_STRING("", out);
}

// 4 行最长配置（合并行）必须能完整回显，status 的缓冲区按最大长度分配。
void max_merged_rows_round_trip() {
  const char* text =
      "deepseek+openrouter@86399s,deepseek+openrouter@86399s,"
      "deepseek+openrouter@86399s,deepseek+openrouter@86399s";
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = quota::kMaxRows;
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_EQUAL_UINT32(4, count);
  char out[quota::kMaxFormattedRowsLength + 1] = {};
  TEST_ASSERT_TRUE(quota::formatRows(rows, count, out, sizeof(out)));
  TEST_ASSERT_EQUAL_STRING(text, out);
  TEST_ASSERT_EQUAL_UINT32(quota::kMaxFormattedRowsLength, strlen(out));
}

// 行数不足 3 时整体居中，行距仍是 16px。
void layouts_center_short_row_sets() {
  quota::RowSlotLayout layout[quota::kMaxRows];
  TEST_ASSERT_TRUE(quota::rowLayout(3, layout));
  TEST_ASSERT_EQUAL_INT16(20, layout[0].textY);
  TEST_ASSERT_EQUAL_INT16(36, layout[1].textY);
  TEST_ASSERT_EQUAL_INT16(52, layout[2].textY);

  TEST_ASSERT_TRUE(quota::rowLayout(2, layout));
  TEST_ASSERT_EQUAL_INT16(28, layout[0].textY);
  TEST_ASSERT_EQUAL_INT16(44, layout[1].textY);

  TEST_ASSERT_TRUE(quota::rowLayout(1, layout));
  TEST_ASSERT_EQUAL_INT16(36, layout[0].textY);

  TEST_ASSERT_FALSE(quota::rowLayout(0, layout));
  TEST_ASSERT_FALSE(quota::rowLayout(5, layout));

  // 4 行：64px 高度只能放下 14px 行距，整体居中（首行墨迹从 y=4 起）。
  TEST_ASSERT_TRUE(quota::rowLayout(4, layout));
  TEST_ASSERT_EQUAL_INT16(15, layout[0].textY);
  TEST_ASSERT_EQUAL_INT16(29, layout[1].textY);
  TEST_ASSERT_EQUAL_INT16(43, layout[2].textY);
  TEST_ASSERT_EQUAL_INT16(57, layout[3].textY);
}

// 线在本行墨迹之下、不压下一行、不出屏、每条线独占一个 8px 页。
void layouts_keep_lines_clear_and_on_separate_pages() {
  for (size_t count = 1; count <= quota::kMaxRows; ++count) {
    quota::RowSlotLayout layout[quota::kMaxRows];
    TEST_ASSERT_TRUE(quota::rowLayout(count, layout));
    TEST_ASSERT_TRUE(quota::rowLayoutFits(count, layout));
    for (size_t i = 0; i < count; ++i) {
      TEST_ASSERT_EQUAL_INT16(layout[i].textY + 2, layout[i].lineY);
      TEST_ASSERT_TRUE(layout[i].lineY > layout[i].textY + 1);
      TEST_ASSERT_TRUE(layout[i].lineY < 64);
    }
    // 1～3 行用 16px 行距，4 行压缩到 14px。
    const int16_t spacing = count == 4 ? 14 : 16;
    for (size_t i = 1; i < count; ++i) {
      TEST_ASSERT_EQUAL_INT16(spacing, layout[i].textY - layout[i - 1].textY);
    }
    // 首行不能因为压缩行距而出屏。
    TEST_ASSERT_TRUE(layout[0].textY - quota::kTextTopRows >= 0);
  }
}

// 布局校验本身要能抓住错误，而不是恒真。
void layout_check_rejects_unsafe_rows() {
  quota::RowSlotLayout layout[3] = {{20, 22}, {36, 38}, {52, 54}};
  TEST_ASSERT_TRUE(quota::rowLayoutFits(3, layout));

  quota::RowSlotLayout overlapping[3] = {{20, 21}, {36, 38}, {52, 54}};
  TEST_ASSERT_FALSE(quota::rowLayoutFits(3, overlapping));  // 线压在本行字上

  quota::RowSlotLayout crossing[2] = {{20, 26}, {36, 38}};
  TEST_ASSERT_FALSE(quota::rowLayoutFits(2, crossing));  // 线越过下一行墨迹

  quota::RowSlotLayout off_screen[1] = {{56, 64}};
  TEST_ASSERT_FALSE(quota::rowLayoutFits(1, off_screen));  // 线出屏
}

// 每行可以覆盖抓取间隔：`@30s` / `@5m` / `@1h`；省略时按来源取默认值。
void per_row_intervals_parse_and_default() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  const char* text = "chatgpt:7d@5m,deepseek@30s";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_EQUAL_UINT32(300, rows[0].intervalSeconds);
  TEST_ASSERT_EQUAL_UINT32(30, rows[1].intervalSeconds);

  const char* defaults = "chatgpt:7d,deepseek";
  TEST_ASSERT_TRUE(quota::parseRows(defaults, strlen(defaults), rows, count));
  TEST_ASSERT_EQUAL_UINT32(quota::kWindowRefreshSeconds, rows[0].intervalSeconds);
  TEST_ASSERT_EQUAL_UINT32(quota::kBalanceRefreshSeconds, rows[1].intervalSeconds);

  const char* hour = "claude@1h";
  TEST_ASSERT_TRUE(quota::parseRows(hour, strlen(hour), rows, count));
  TEST_ASSERT_EQUAL_UINT32(3600, rows[0].intervalSeconds);

  // 允许范围的边界值：10 秒与 24 小时。
  const char* edges = "chatgpt:7d@10s,deepseek@24h";
  TEST_ASSERT_TRUE(quota::parseRows(edges, strlen(edges), rows, count));
  TEST_ASSERT_EQUAL_UINT32(10, rows[0].intervalSeconds);
  TEST_ASSERT_EQUAL_UINT32(86400, rows[1].intervalSeconds);
}

void malformed_intervals_are_rejected() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 7;
  const char* invalid[] = {
      "chatgpt:7d@", "chatgpt:7d@0s", "chatgpt:7d@5", "chatgpt:7d@5x",
      "chatgpt:7d@5m30s", "chatgpt:7d@-5m", "chatgpt:7d@5m,", "chatgpt:7d@9s",
      "chatgpt:7d@25h", "chatgpt@5m@30s",
  };
  for (const char* text : invalid) {
    count = 7;
    TEST_ASSERT_FALSE(quota::parseRows(text, strlen(text), rows, count));
    TEST_ASSERT_EQUAL_UINT32(0, count);
  }
}

// 同一来源占两行时抓取节奏取最短，两行都不会比用户设定的更旧。
void shared_source_uses_the_shortest_interval() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  const char* text = "chatgpt:5h@1h,chatgpt:7d@5m,deepseek";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_EQUAL_UINT32(300, quota::sourceIntervalSeconds(rows, count, quota::RowSource::kChatgpt));
  TEST_ASSERT_EQUAL_UINT32(50, quota::sourceIntervalSeconds(rows, count, quota::RowSource::kDeepseek));
  TEST_ASSERT_EQUAL_UINT32(600, quota::sourceIntervalSeconds(rows, count, quota::RowSource::kClaude));
}

// 回显总是带上实际生效的间隔，读的人不用再记默认值。
void rows_format_always_includes_the_interval() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  char out[96];
  const char* text = "chatgpt:7d,deepseek@30s";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_TRUE(quota::formatRows(rows, count, out, sizeof(out)));
  TEST_ASSERT_EQUAL_STRING("chatgpt:7d@10m,deepseek@30s", out);

  const char* defaults = "chatgpt:7d,deepseek,openrouter";
  TEST_ASSERT_TRUE(quota::parseRows(defaults, strlen(defaults), rows, count));
  TEST_ASSERT_TRUE(quota::formatRows(rows, count, out, sizeof(out)));
  TEST_ASSERT_EQUAL_STRING("chatgpt:7d@10m,deepseek@50s,openrouter@50s", out);
}

// 4 行配置：顺序即行序，回显带各自的窗口和间隔；5 项仍然拒绝。
void four_rows_parse_and_format() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  char out[128];
  const char* text = "chatgpt:7d,antigravity,deepseek,openrouter";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_EQUAL_UINT32(4, count);
  TEST_ASSERT_TRUE(rows[1].source == RowSource::kAntigravity);
  TEST_ASSERT_TRUE(quota::formatRows(rows, count, out, sizeof(out)));
  TEST_ASSERT_EQUAL_STRING("chatgpt:7d@10m,antigravity:7d@10m,deepseek@50s,openrouter@50s", out);

  const char* five = "chatgpt:7d,deepseek,openrouter,claude,claude";
  TEST_ASSERT_FALSE(quota::parseRows(five, strlen(five), rows, count));
}

// Antigravity 的 Gemini 池只有 7d；写 :5h 是配置错误（3p 池的 5h 另测）。
void antigravity_gemini_rejects_five_hour() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  const char* text = "antigravity:7d,deepseek";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_EQUAL_UINT32(2, count);
  TEST_ASSERT_TRUE(rows[0].source == RowSource::kAntigravity);
  TEST_ASSERT_TRUE(rows[0].window == WindowKind::kSevenDay);
  // 省略窗口时同样落到 7d。
  const char* bare = "antigravity,deepseek";
  TEST_ASSERT_TRUE(quota::parseRows(bare, strlen(bare), rows, count));
  TEST_ASSERT_TRUE(rows[0].window == WindowKind::kSevenDay);
  const char* five = "antigravity:5h";
  TEST_ASSERT_FALSE(quota::parseRows(five, strlen(five), rows, count));
  // 余额来源仍然不接受任何窗口。
  const char* balanceWindow = "deepseek:7d";
  TEST_ASSERT_FALSE(quota::parseRows(balanceWindow, strlen(balanceWindow), rows, count));
}

// 回显把 antigravity 写成带窗口的规范形式；窗口行默认 10 分钟。
void antigravity_rows_format_with_window_and_interval() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  char out[96];
  const char* text = "antigravity,deepseek";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_TRUE(quota::formatRows(rows, count, out, sizeof(out)));
  TEST_ASSERT_EQUAL_STRING("antigravity:7d@10m,deepseek@50s", out);
}

// 徽标字母按厂商取：ChatGPT→O、Antigravity→G、Claude→A，余额行没有徽标。
void badge_letters_follow_the_vendor() {
  TEST_ASSERT_EQUAL_STRING("O", quota::rowBadgeLetter(RowSource::kChatgpt));
  TEST_ASSERT_EQUAL_STRING("G", quota::rowBadgeLetter(RowSource::kAntigravity));
  TEST_ASSERT_EQUAL_STRING("A", quota::rowBadgeLetter(RowSource::kClaude));
  TEST_ASSERT_NULL(quota::rowBadgeLetter(RowSource::kDeepseek));
  TEST_ASSERT_NULL(quota::rowBadgeLetter(RowSource::kOpenrouter));
  TEST_ASSERT_NULL(quota::rowBadgeLetter(RowSource::kDeepseekOpenrouter));
}

// Gemini 池继续用 G；Claude/GPT（3p）池改用 C，其他厂商不变。
void window_badge_letter_uses_c_for_three_party() {
  quota::RowConfig row{};
  row.source = RowSource::kAntigravity;
  row.window = WindowKind::kSevenDay;
  TEST_ASSERT_EQUAL_STRING("G", quota::windowBadgeLetter(row));
  row.window = WindowKind::kThreePartySevenDay;
  TEST_ASSERT_EQUAL_STRING("C", quota::windowBadgeLetter(row));
  row.window = WindowKind::kThreePartyFiveHour;
  TEST_ASSERT_EQUAL_STRING("C", quota::windowBadgeLetter(row));

  row.source = RowSource::kChatgpt;
  row.window = WindowKind::kSevenDay;
  TEST_ASSERT_EQUAL_STRING("O", quota::windowBadgeLetter(row));
  row.source = RowSource::kClaude;
  row.window = WindowKind::kFiveHour;
  TEST_ASSERT_EQUAL_STRING("A", quota::windowBadgeLetter(row));
  row.source = RowSource::kDeepseek;
  TEST_ASSERT_NULL(quota::windowBadgeLetter(row));
}

// 只有 Antigravity 3p 使用无外框白色 C；Gemini 和其他来源仍走实心块。
void window_badge_plain_only_for_antigravity_three_party() {
  quota::RowConfig row{};
  row.source = RowSource::kAntigravity;
  row.window = WindowKind::kSevenDay;
  TEST_ASSERT_FALSE(quota::windowBadgePlain(row));
  row.window = WindowKind::kThreePartySevenDay;
  TEST_ASSERT_TRUE(quota::windowBadgePlain(row));
  row.window = WindowKind::kThreePartyFiveHour;
  TEST_ASSERT_TRUE(quota::windowBadgePlain(row));

  row.source = RowSource::kChatgpt;
  row.window = WindowKind::kSevenDay;
  TEST_ASSERT_FALSE(quota::windowBadgePlain(row));
  row.source = RowSource::kClaude;
  row.window = WindowKind::kFiveHour;
  TEST_ASSERT_FALSE(quota::windowBadgePlain(row));
  row.source = RowSource::kDeepseek;
  row.window = WindowKind::kSevenDay;
  TEST_ASSERT_FALSE(quota::windowBadgePlain(row));
}

// 只有窗口行带徽标；5h 能力单独判断，Antigravity 没有。
void only_window_rows_have_badges_and_five_hour_is_chatgpt_claude_only() {
  TEST_ASSERT_TRUE(quota::isWindowSource(RowSource::kAntigravity));
  TEST_ASSERT_FALSE(quota::isWindowSource(RowSource::kDeepseek));
  TEST_ASSERT_FALSE(quota::isWindowSource(RowSource::kDeepseekOpenrouter));
  TEST_ASSERT_FALSE(quota::supportsFiveHour(RowSource::kDeepseekOpenrouter));
  TEST_ASSERT_TRUE(quota::supportsFiveHour(RowSource::kChatgpt));
  TEST_ASSERT_TRUE(quota::supportsFiveHour(RowSource::kClaude));
  TEST_ASSERT_FALSE(quota::supportsFiveHour(RowSource::kAntigravity));
  for (RowSource source :
       {RowSource::kChatgpt, RowSource::kClaude, RowSource::kAntigravity}) {
    TEST_ASSERT_NOT_NULL(quota::rowBadgeLetter(source));
  }
}

// 用户 2026-12-20 确认的别名：gemini / agy 等价于 antigravity，回显写规范名。
void aliases_map_to_antigravity_and_format_canonically() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  const char* text = "gemini:7d,agy:3p-7d";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_EQUAL_UINT32(2, count);
  TEST_ASSERT_TRUE(rows[0].source == RowSource::kAntigravity);
  TEST_ASSERT_TRUE(rows[0].window == WindowKind::kSevenDay);
  TEST_ASSERT_TRUE(rows[1].source == RowSource::kAntigravity);
  TEST_ASSERT_TRUE(rows[1].window == WindowKind::kThreePartySevenDay);
  char out[96];
  TEST_ASSERT_TRUE(quota::formatRows(rows, count, out, sizeof(out)));
  TEST_ASSERT_EQUAL_STRING("antigravity:7d@10m,antigravity:3p-7d@10m", out);
  const char* bare = "gemini,agy";
  TEST_ASSERT_TRUE(quota::parseRows(bare, strlen(bare), rows, count));
  TEST_ASSERT_TRUE(rows[0].window == WindowKind::kSevenDay);
  TEST_ASSERT_TRUE(rows[1].window == WindowKind::kSevenDay);
}

// Antigravity 的 3p（Claude/GPT）池支持 7d 和 5h；Gemini 池的 :5h 仍不接受。
void antigravity_supports_three_party_windows() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  const char* text = "antigravity:3p-7d,antigravity:3p-5h";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_EQUAL_UINT32(2, count);
  TEST_ASSERT_TRUE(rows[0].window == WindowKind::kThreePartySevenDay);
  TEST_ASSERT_TRUE(rows[1].window == WindowKind::kThreePartyFiveHour);
  TEST_ASSERT_TRUE(quota::isThreePartyWindow(rows[0].window));
  TEST_ASSERT_TRUE(quota::isSevenDayWindow(rows[0].window));
  TEST_ASSERT_FALSE(quota::isSevenDayWindow(rows[1].window));
  TEST_ASSERT_TRUE(quota::isThreePartyWindow(rows[1].window));
  const char* bare = "antigravity";
  TEST_ASSERT_TRUE(quota::parseRows(bare, strlen(bare), rows, count));
  TEST_ASSERT_TRUE(rows[0].window == WindowKind::kSevenDay);
  const char* invalid[] = {"antigravity:5h", "antigravity:3p", "antigravity:3p7d",
                           "antigravity:3p-1d"};
  for (const char* t : invalid) {
    TEST_ASSERT_FALSE(quota::parseRows(t, strlen(t), rows, count));
  }
}

// 合并余额行：只接受 deepseek+openrouter 这一种组合，可带 @interval，不能带窗口。
void merged_balance_row_parses_and_formats() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  const char* text = "deepseek+openrouter@30s";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_EQUAL_UINT32(1, count);
  TEST_ASSERT_TRUE(rows[0].source == RowSource::kDeepseekOpenrouter);
  TEST_ASSERT_FALSE(quota::isWindowSource(rows[0].source));
  TEST_ASSERT_NULL(quota::rowBadgeLetter(rows[0].source));
  TEST_ASSERT_EQUAL_UINT32(30, rows[0].intervalSeconds);
  char out[96];
  TEST_ASSERT_TRUE(quota::formatRows(rows, count, out, sizeof(out)));
  TEST_ASSERT_EQUAL_STRING("deepseek+openrouter@30s", out);
  const char* bare = "deepseek+openrouter";
  TEST_ASSERT_TRUE(quota::parseRows(bare, strlen(bare), rows, count));
  TEST_ASSERT_EQUAL_UINT32(quota::kBalanceRefreshSeconds, rows[0].intervalSeconds);
  TEST_ASSERT_TRUE(quota::formatRows(rows, count, out, sizeof(out)));
  TEST_ASSERT_EQUAL_STRING("deepseek+openrouter@50s", out);
  const char* invalid[] = {"openrouter+deepseek", "deepseek+deepseek",
                           "deepseek+openrouter+claude", "deepseek+openrouter:7d",
                           "deepseek+openrouter@", "deepseek+openrouter@9s"};
  for (const char* t : invalid) {
    TEST_ASSERT_FALSE(quota::parseRows(t, strlen(t), rows, count));
  }
}

// 设备侧合并行与单平台多账号冲突：任一平台 key 数 >1 时拒绝。
void merged_balance_rejects_multi_key_accounts() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  const char* merged = "deepseek+openrouter";
  TEST_ASSERT_TRUE(quota::parseRows(merged, strlen(merged), rows, count));
  TEST_ASSERT_FALSE(quota::mergedBalanceConflictsWithMultiKey(rows, count, 1, 1));
  TEST_ASSERT_TRUE(quota::mergedBalanceConflictsWithMultiKey(rows, count, 2, 1));
  TEST_ASSERT_TRUE(quota::mergedBalanceConflictsWithMultiKey(rows, count, 1, 2));
  const char* separate = "deepseek,openrouter";
  TEST_ASSERT_TRUE(quota::parseRows(separate, strlen(separate), rows, count));
  TEST_ASSERT_FALSE(quota::mergedBalanceConflictsWithMultiKey(rows, count, 2, 2));
}

// 合并行同时启用 DeepSeek 与 OpenRouter，取两边最短的间隔。
void merged_source_interval_covers_both_platforms() {
  quota::RowConfig rows[quota::kMaxRows];
  size_t count = 0;
  const char* text = "deepseek+openrouter@20s,deepseek@2m";
  TEST_ASSERT_TRUE(quota::parseRows(text, strlen(text), rows, count));
  TEST_ASSERT_EQUAL_UINT32(20, quota::sourceIntervalSeconds(rows, count, RowSource::kDeepseek));
  TEST_ASSERT_EQUAL_UINT32(20, quota::sourceIntervalSeconds(rows, count, RowSource::kOpenrouter));
  const char* only = "deepseek+openrouter@30s";
  TEST_ASSERT_TRUE(quota::parseRows(only, strlen(only), rows, count));
  TEST_ASSERT_EQUAL_UINT32(30, quota::sourceIntervalSeconds(rows, count, RowSource::kDeepseek));
  TEST_ASSERT_EQUAL_UINT32(30, quota::sourceIntervalSeconds(rows, count, RowSource::kOpenrouter));
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(default_rows_parse_in_order);
  RUN_TEST(window_suffix_and_whitespace_are_accepted);
  RUN_TEST(malformed_rows_are_rejected_whole);
  RUN_TEST(rows_format_back_to_canonical_text);
  RUN_TEST(max_merged_rows_round_trip);
  RUN_TEST(layouts_center_short_row_sets);
  RUN_TEST(layouts_keep_lines_clear_and_on_separate_pages);
  RUN_TEST(layout_check_rejects_unsafe_rows);
  RUN_TEST(per_row_intervals_parse_and_default);
  RUN_TEST(malformed_intervals_are_rejected);
  RUN_TEST(shared_source_uses_the_shortest_interval);
  RUN_TEST(rows_format_always_includes_the_interval);
  RUN_TEST(four_rows_parse_and_format);
  RUN_TEST(antigravity_gemini_rejects_five_hour);
  RUN_TEST(antigravity_rows_format_with_window_and_interval);
  RUN_TEST(badge_letters_follow_the_vendor);
  RUN_TEST(window_badge_letter_uses_c_for_three_party);
  RUN_TEST(window_badge_plain_only_for_antigravity_three_party);
  RUN_TEST(only_window_rows_have_badges_and_five_hour_is_chatgpt_claude_only);
  RUN_TEST(aliases_map_to_antigravity_and_format_canonically);
  RUN_TEST(antigravity_supports_three_party_windows);
  RUN_TEST(merged_balance_row_parses_and_formats);
  RUN_TEST(merged_balance_rejects_multi_key_accounts);
  RUN_TEST(merged_source_interval_covers_both_platforms);
  return UNITY_END();
}

