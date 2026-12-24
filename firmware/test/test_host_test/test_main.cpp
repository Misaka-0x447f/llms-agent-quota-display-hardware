#include <string.h>
#include <string>

#include <unity.h>

#include "../../src/auto_start_targets.h"
#include "../../src/host_test.h"
#include "../../src/ui_text.h"

void setUp() {}
void tearDown() {}

void targets_follow_row_order_and_deduplicate() {
  const quota::RowConfig rows[] = {
      {quota::RowSource::kAntigravity, quota::WindowKind::kSevenDay, 180},
      {quota::RowSource::kAntigravity, quota::WindowKind::kSevenDay, 180},
      {quota::RowSource::kAntigravity, quota::WindowKind::kThreePartySevenDay, 180},
      {quota::RowSource::kChatgpt, quota::WindowKind::kSevenDay, 180},
  };
  quota::AutoStartTarget targets[3];
  const size_t count =
      quota::collectAutoStartTargets(rows, 4, targets, quota::kAutoStartTargetCount);
  TEST_ASSERT_EQUAL_UINT32(3, count);
  TEST_ASSERT_TRUE(targets[0] == quota::AutoStartTarget::kAntigravityGemini);
  TEST_ASSERT_TRUE(targets[1] == quota::AutoStartTarget::kAntigravity3p);
  TEST_ASSERT_TRUE(targets[2] == quota::AutoStartTarget::kChatgpt);
}

void targets_exclude_non_seven_day_and_unsupported_sources() {
  const quota::RowConfig rows[] = {
      {quota::RowSource::kChatgpt, quota::WindowKind::kFiveHour, 180},
      {quota::RowSource::kClaude, quota::WindowKind::kSevenDay, 180},
      {quota::RowSource::kAntigravity, quota::WindowKind::kThreePartyFiveHour, 180},
      {quota::RowSource::kDeepseek, quota::WindowKind::kSevenDay, 50},
      {quota::RowSource::kOpenrouter, quota::WindowKind::kSevenDay, 50},
      {quota::RowSource::kDeepseekOpenrouter, quota::WindowKind::kSevenDay, 50},
  };
  quota::AutoStartTarget targets[3];
  const size_t count =
      quota::collectAutoStartTargets(rows, 6, targets, quota::kAutoStartTargetCount);
  TEST_ASSERT_EQUAL_UINT32(0, count);
}

void targets_are_capped_by_output_capacity() {
  const quota::RowConfig rows[] = {
      {quota::RowSource::kChatgpt, quota::WindowKind::kSevenDay, 180},
      {quota::RowSource::kAntigravity, quota::WindowKind::kSevenDay, 180},
      {quota::RowSource::kAntigravity, quota::WindowKind::kThreePartySevenDay, 180},
  };
  quota::AutoStartTarget targets[2];
  const size_t count = quota::collectAutoStartTargets(rows, 3, targets, 2);
  TEST_ASSERT_EQUAL_UINT32(2, count);
  TEST_ASSERT_TRUE(targets[0] == quota::AutoStartTarget::kChatgpt);
  TEST_ASSERT_TRUE(targets[1] == quota::AutoStartTarget::kAntigravityGemini);
  TEST_ASSERT_EQUAL_UINT32(0,
      quota::collectAutoStartTargets(rows, 3, targets, 0));
}

void text_width_matches_the_device_font() {
  TEST_ASSERT_EQUAL_INT16(6, ui_text::textWidth("A"));
  TEST_ASSERT_EQUAL_INT16(12, ui_text::textWidth("中"));
  TEST_ASSERT_EQUAL_INT16(18, ui_text::textWidth("a中"));
  TEST_ASSERT_EQUAL_INT16(0, ui_text::textWidth(""));
}

void wrapping_splits_ascii_by_six_pixels_and_utf8_by_twelve() {
  TEST_ASSERT_EQUAL_UINT32(1, ui_text::lineCount("123456789012345678901", 128));
  TEST_ASSERT_EQUAL_UINT32(2, ui_text::lineCount("1234567890123456789012", 128));
  TEST_ASSERT_EQUAL_UINT32(1, ui_text::lineCount("一二三四五六七八九十", 128));
  TEST_ASSERT_EQUAL_UINT32(2, ui_text::lineCount("一二三四五六七八九十一", 128));
  TEST_ASSERT_EQUAL_UINT32(0, ui_text::lineCount("", 128));
}

void ten_four_byte_characters_fill_one_line() {
  std::string line;
  for (int i = 0; i < 10; ++i) line += "\xF0\x9F\x98\x80";
  ui_text::Line parsed;
  const char* cursor = line.c_str();
  TEST_ASSERT_TRUE(ui_text::nextLine(cursor, 128, parsed));
  TEST_ASSERT_EQUAL_UINT32(40, static_cast<size_t>(parsed.end - parsed.begin));
}

void malformed_utf8_is_bounded_and_counts_as_replacement() {
  const char danglingTwo[] = {static_cast<char>(0xC3), '\0'};
  const char danglingThree[] = {static_cast<char>(0xE4), static_cast<char>(0xB8), '\0'};
  const char fourByte[] = {static_cast<char>(0xF0), static_cast<char>(0x9F),
                           static_cast<char>(0x98), static_cast<char>(0x80), '\0'};
  const char loneContinuation[] = {static_cast<char>(0x80), '\0'};
  TEST_ASSERT_EQUAL_INT16(12, ui_text::textWidth(danglingTwo));
  TEST_ASSERT_EQUAL_INT16(24, ui_text::textWidth(danglingThree));
  TEST_ASSERT_EQUAL_INT16(12, ui_text::textWidth(fourByte));
  TEST_ASSERT_EQUAL_INT16(12, ui_text::textWidth(loneContinuation));
  TEST_ASSERT_EQUAL_UINT32(1, ui_text::lineCount(danglingTwo, 128));
  TEST_ASSERT_EQUAL_UINT32(1, ui_text::lineCount(danglingThree, 128));
  TEST_ASSERT_EQUAL_UINT32(1, ui_text::lineCount(fourByte, 128));
}

void wrapping_honours_forced_line_breaks() {
  TEST_ASSERT_EQUAL_UINT32(2, ui_text::lineCount("a\nb", 128));
  TEST_ASSERT_EQUAL_UINT32(2, ui_text::lineCount("a\r\nb", 128));
  TEST_ASSERT_EQUAL_UINT32(3, ui_text::lineCount("a\n\nb", 128));
}

void detail_normalization_keeps_it_one_paragraph() {
  char output[32];
  const size_t length = host_test::normalizeDetail("a\nb\r\nc", output, sizeof(output));
  TEST_ASSERT_EQUAL_UINT32(6, length);
  TEST_ASSERT_EQUAL_STRING("a b  c", output);
}

void detail_normalization_can_run_in_place() {
  char buffer[32] = "a\nb\r\nc";
  const size_t length =
      host_test::normalizeDetail(buffer, buffer, sizeof(buffer));
  TEST_ASSERT_EQUAL_UINT32(6, length);
  TEST_ASSERT_EQUAL_STRING("a b  c", buffer);
}

void detail_normalization_respects_capacity() {
  char output[4];
  const size_t length = host_test::normalizeDetail("abcdef", output, sizeof(output));
  TEST_ASSERT_EQUAL_UINT32(3, length);
  TEST_ASSERT_EQUAL_STRING("abc", output);
}

void page_set_starts_with_a_summary_page() {
  const host_test::ResultView results[] = {
      {true, ""}, {true, ""}, {true, ""},
  };
  const host_test::PageSet pages = host_test::buildPages(results, 3, 128);
  TEST_ASSERT_EQUAL_UINT32(1, pages.count);
  TEST_ASSERT_EQUAL_INT16(-1, pages.pages[0].slot);
}

void page_set_adds_one_page_per_short_failure() {
  const host_test::ResultView results[] = {
      {true, ""}, {false, "无法连接 CLI 服务器"}, {true, ""},
  };
  const host_test::PageSet pages = host_test::buildPages(results, 3, 128);
  TEST_ASSERT_EQUAL_UINT32(2, pages.count);
  TEST_ASSERT_EQUAL_INT16(1, pages.pages[1].slot);
  TEST_ASSERT_EQUAL_INT16(0, pages.pages[1].firstLine);
}

void page_set_pages_a_long_failure_detail() {
  const char* longDetail =
      "0123456789012345678901234567890123456789012345678901234567890123456789";
  TEST_ASSERT_EQUAL_UINT32(70, strlen(longDetail));
  const host_test::ResultView results[] = {
      {false, longDetail},
  };
  const host_test::PageSet pages = host_test::buildPages(results, 1, 128);
  TEST_ASSERT_EQUAL_UINT32(3, pages.count);
  TEST_ASSERT_EQUAL_INT16(0, pages.pages[1].firstLine);
  TEST_ASSERT_EQUAL_INT16(3, pages.pages[2].firstLine);
}

void page_set_orders_multiple_failures_after_the_summary() {
  const host_test::ResultView results[] = {
      {true, ""}, {false, "原因一"}, {false, "原因二"},
  };
  const host_test::PageSet pages = host_test::buildPages(results, 3, 128);
  TEST_ASSERT_EQUAL_UINT32(3, pages.count);
  TEST_ASSERT_EQUAL_INT16(1, pages.pages[1].slot);
  TEST_ASSERT_EQUAL_INT16(2, pages.pages[2].slot);
}

void page_set_keeps_a_page_for_a_failure_without_detail() {
  const host_test::ResultView results[] = {
      {false, ""},
  };
  const host_test::PageSet pages = host_test::buildPages(results, 1, 128);
  TEST_ASSERT_EQUAL_UINT32(2, pages.count);
  TEST_ASSERT_EQUAL_INT16(0, pages.pages[1].slot);
}

void page_set_supports_three_max_length_failures() {
  std::string detail;
  detail.reserve(500 * 3);
  for (int i = 0; i < 500; ++i) detail += "中";
  const host_test::ResultView results[] = {
      {false, detail.c_str()}, {false, detail.c_str()}, {false, detail.c_str()},
  };
  const host_test::PageSet pages = host_test::buildPages(results, 3, 128);
  // 每目标 500 个汉字、每行 10 字、每页 3 行 => 17 页；加总览共 52 页。
  TEST_ASSERT_EQUAL_UINT32(52, pages.count);
  TEST_ASSERT_TRUE(pages.count <= host_test::kMaxPages);
}

void page_set_without_targets_still_has_a_summary() {
  const host_test::PageSet pages = host_test::buildPages(nullptr, 0, 128);
  TEST_ASSERT_EQUAL_UINT32(1, pages.count);
  TEST_ASSERT_EQUAL_INT16(-1, pages.pages[0].slot);
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(targets_follow_row_order_and_deduplicate);
  RUN_TEST(targets_exclude_non_seven_day_and_unsupported_sources);
  RUN_TEST(targets_are_capped_by_output_capacity);
  RUN_TEST(text_width_matches_the_device_font);
  RUN_TEST(wrapping_splits_ascii_by_six_pixels_and_utf8_by_twelve);
  RUN_TEST(ten_four_byte_characters_fill_one_line);
  RUN_TEST(malformed_utf8_is_bounded_and_counts_as_replacement);
  RUN_TEST(wrapping_honours_forced_line_breaks);
  RUN_TEST(detail_normalization_keeps_it_one_paragraph);
  RUN_TEST(detail_normalization_can_run_in_place);
  RUN_TEST(detail_normalization_respects_capacity);
  RUN_TEST(page_set_starts_with_a_summary_page);
  RUN_TEST(page_set_adds_one_page_per_short_failure);
  RUN_TEST(page_set_pages_a_long_failure_detail);
  RUN_TEST(page_set_orders_multiple_failures_after_the_summary);
  RUN_TEST(page_set_keeps_a_page_for_a_failure_without_detail);
  RUN_TEST(page_set_supports_three_max_length_failures);
  RUN_TEST(page_set_without_targets_still_has_a_summary);
  return UNITY_END();
}
