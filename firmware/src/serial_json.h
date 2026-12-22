#pragma once

#include <stddef.h>

#include "cJSON.h"

namespace serial_json {
// 一条串口输入只能包含一个完整的 JSON 值（允许尾部空白）；命令对象的结构由
// 调用方校验。cJSON 默认会忽略第一个值之后的尾随内容；上一帧残留的完整对象与
// 下一帧拼在一起时，不能只解析出旧命令就执行。解析失败或有多余内容时返回 nullptr。
inline cJSON* parseCompleteLine(const char* text, size_t length) {
  const char* end = nullptr;
  cJSON* root = cJSON_ParseWithLengthOpts(text, length, &end, false);
  if (root == nullptr) return nullptr;
  const char* limit = text + length;
  while (end < limit &&
         (*end == ' ' || *end == '\t' || *end == '\r' || *end == '\n')) {
    ++end;
  }
  if (end != limit) {
    cJSON_Delete(root);
    return nullptr;
  }
  return root;
}
}  // namespace serial_json
