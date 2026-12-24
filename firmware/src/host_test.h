#pragma once

#include <stddef.h>
#include <stdint.h>

#include "ui_text.h"

// 手动测试刷新主机的纯分页模型：第 0 页是总览，后面的页是失败目标的原因文本。
// 文本按 ui_text 的像素宽度换行；每页 3 行正文。UI 绘制在 main.cpp。
namespace host_test {

constexpr size_t kMaxTargets = 3;
constexpr size_t kTextLinesPerPage = 3;
constexpr size_t kMaxPages = 64;

// 保持 C++11 聚合类型，固件原生测试用 -std=c++11。
// 手动测试的失败详情只用作单段文本：把服务端可能带回的 CR/LF 改成空格，避免
// 连续空行把页数耗尽；容量按服务器 detail 上限（500 个 Unicode 字符）留足。
// 页数上限也相应提高，给三个失败目标都保留足够的原因页。
inline size_t normalizeDetail(const char* input, char* output, size_t capacity) {
  if (output == nullptr || capacity == 0) return 0;
  size_t written = 0;
  if (input != nullptr) {
    for (; *input != '\0' && written + 1 < capacity; ++input) {
      const char c = (*input == '\r' || *input == '\n') ? ' ' : *input;
      output[written++] = c;
    }
  }
  output[written] = '\0';
  return written;
}

struct ResultView {
  bool success;
  const char* detail;
};

struct Page {
  int16_t slot;      // -1 = 总览页；否则是目标下标
  int16_t firstLine;  // 原因文本的起始行
};

struct PageSet {
  Page pages[kMaxPages];
  size_t count;
};

inline PageSet buildPages(const ResultView results[], size_t count, int16_t maxTextWidth) {
  PageSet set{};
  set.pages[set.count++] = Page{-1, 0};
  const size_t limit = count > kMaxTargets ? kMaxTargets : count;
  for (size_t slot = 0; slot < limit; ++slot) {
    if (results[slot].success) continue;
    size_t lines = results[slot].detail != nullptr
                       ? ui_text::lineCount(results[slot].detail, maxTextWidth)
                       : 0;
    if (lines == 0) lines = 1;
    for (size_t first = 0; first < lines && set.count < kMaxPages;
         first += kTextLinesPerPage) {
      set.pages[set.count++] = Page{static_cast<int16_t>(slot),
                                    static_cast<int16_t>(first)};
    }
  }
  return set;
}

}  // namespace host_test
