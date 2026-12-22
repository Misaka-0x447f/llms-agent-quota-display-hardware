#include <unity.h>

#include <string.h>

#include "../../src/serial_json.h"

void setUp() {}
void tearDown() {}

void accepts_single_object_with_trailing_whitespace() {
  const char* line = "{\"cmd\":\"status\"} \t";
  cJSON* root = serial_json::parseCompleteLine(line, strlen(line));
  TEST_ASSERT_NOT_NULL(root);
  cJSON_Delete(root);
}

void rejects_trailing_object() {
  const char* line = "{\"a\":1}{\"b\":2}";
  TEST_ASSERT_NULL(serial_json::parseCompleteLine(line, strlen(line)));
}

void rejects_trailing_garbage() {
  const char* line = "{\"a\":1} extra";
  TEST_ASSERT_NULL(serial_json::parseCompleteLine(line, strlen(line)));
}

void rejects_incomplete_json() {
  const char* line = "{\"a\":1";
  TEST_ASSERT_NULL(serial_json::parseCompleteLine(line, strlen(line)));
}

void rejects_empty_line() {
  const char* line = "";
  TEST_ASSERT_NULL(serial_json::parseCompleteLine(line, strlen(line)));
}

void accepts_exact_length_without_nul() {
  char line[] = {'{', '"', 'a', '"', ':', '1', '}'};
  cJSON* root = serial_json::parseCompleteLine(line, sizeof(line));
  TEST_ASSERT_NOT_NULL(root);
  cJSON_Delete(root);
}

void rejects_whitespace_only_and_embedded_nul() {
  const char* whitespace = " \t";
  TEST_ASSERT_NULL(serial_json::parseCompleteLine(whitespace, strlen(whitespace)));
  char embedded[] = {'{', '"', 'a', '"', ':', '1', '}', '\0', '{', '"', 'b', '"', ':', '2', '}'};
  TEST_ASSERT_NULL(serial_json::parseCompleteLine(embedded, sizeof(embedded)));
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(accepts_single_object_with_trailing_whitespace);
  RUN_TEST(rejects_trailing_object);
  RUN_TEST(rejects_trailing_garbage);
  RUN_TEST(rejects_incomplete_json);
  RUN_TEST(rejects_empty_line);
  RUN_TEST(accepts_exact_length_without_nul);
  RUN_TEST(rejects_whitespace_only_and_embedded_nul);
  return UNITY_END();
}
