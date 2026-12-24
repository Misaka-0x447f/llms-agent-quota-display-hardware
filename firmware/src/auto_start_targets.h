#pragma once

#include <stddef.h>
#include <stdint.h>

#include "row_config.h"

// 自动开始 7d 窗口（用户 2026-12-20）。只包含服务器支持的三个目标；
// Claude 本轮不支持，设备直接跳过。目标映射不依赖 Arduino，方便主机测试。
namespace quota {

enum class AutoStartTarget : uint8_t {
  kChatgpt,
  kAntigravityGemini,
  kAntigravity3p,
  kCount,
};

constexpr size_t kAutoStartTargetCount = static_cast<size_t>(AutoStartTarget::kCount);

// 只有 7d 窗口和服务器支持的三个目标参与自动开始；Claude/5h 明确跳过。
inline bool autoStartTargetForRow(const RowConfig& row, AutoStartTarget& target) {
  if (row.source == RowSource::kChatgpt && row.window == WindowKind::kSevenDay) {
    target = AutoStartTarget::kChatgpt;
    return true;
  }
  if (row.source == RowSource::kAntigravity) {
    if (row.window == WindowKind::kSevenDay) {
      target = AutoStartTarget::kAntigravityGemini;
      return true;
    }
    if (row.window == WindowKind::kThreePartySevenDay) {
      target = AutoStartTarget::kAntigravity3p;
      return true;
    }
  }
  return false;
}

// 按 rows 顺序收集 7d 目标并去重。out 的容量由 max 决定；返回实际数量。
inline size_t collectAutoStartTargets(const RowConfig* rows, size_t count,
                                      AutoStartTarget* out, size_t max) {
  size_t collected = 0;
  for (size_t i = 0; i < count && collected < max; ++i) {
    AutoStartTarget target;
    if (!autoStartTargetForRow(rows[i], target)) continue;
    bool seen = false;
    for (size_t j = 0; j < collected; ++j) {
      if (out[j] == target) {
        seen = true;
        break;
      }
    }
    if (!seen) out[collected++] = target;
  }
  return collected;
}

}  // namespace quota
