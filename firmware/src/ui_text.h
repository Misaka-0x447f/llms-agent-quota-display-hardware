#pragma once

#include <stddef.h>
#include <stdint.h>

// 设备 UI 文本的纯工具：中文字形固定 12×12、ASCII 固定 6×12。
// 与 main.cpp 的 drawUiText/uiTextWidth 保持相同宽度，供测试和分页共用。
namespace ui_text {

constexpr int16_t kAsciiWidth = 6;
constexpr int16_t kGlyphWidth = 12;

// 只接受合法 2/3 字节 UTF-8；4 字节（UI 字体没有字形）和残缺/非法序列按字符
// 宽度返回 U+FFFD 占位。每个分支在读取后续字节前都检查 NUL/续字节，避免服务端
// 文本被 snprintf 截断到多字节中间后越过字符串末尾读取。
inline uint16_t nextCodepoint(const char*& cursor) {
  const uint8_t first = static_cast<uint8_t>(*cursor);
  if (first == 0) return 0;
  if (first < 0x80) {
    ++cursor;
    return first;
  }
  if ((first & 0xE0) == 0xC0) {
    const uint8_t second = static_cast<uint8_t>(cursor[1]);
    if ((second & 0xC0) != 0x80) {
      ++cursor;
      return 0xFFFD;
    }
    const uint16_t codepoint =
        static_cast<uint16_t>(((first & 0x1F) << 6) | (second & 0x3F));
    cursor += 2;
    return codepoint < 0x80 ? 0xFFFD : codepoint;
  }
  if ((first & 0xF0) == 0xE0) {
    const uint8_t second = static_cast<uint8_t>(cursor[1]);
    if ((second & 0xC0) != 0x80) {
      ++cursor;
      return 0xFFFD;
    }
    const uint8_t third = static_cast<uint8_t>(cursor[2]);
    if ((third & 0xC0) != 0x80) {
      ++cursor;
      return 0xFFFD;
    }
    const uint16_t codepoint = static_cast<uint16_t>(
        ((first & 0x0F) << 12) | ((second & 0x3F) << 6) | (third & 0x3F));
    cursor += 3;
    if (codepoint < 0x800 || (codepoint >= 0xD800 && codepoint <= 0xDFFF)) {
      return 0xFFFD;
    }
    return codepoint;
  }
  if ((first & 0xF8) == 0xF0) {
    const uint8_t second = static_cast<uint8_t>(cursor[1]);
    if ((second & 0xC0) != 0x80) {
      ++cursor;
      return 0xFFFD;
    }
    const uint8_t third = static_cast<uint8_t>(cursor[2]);
    if ((third & 0xC0) != 0x80) {
      ++cursor;
      return 0xFFFD;
    }
    const uint8_t fourth = static_cast<uint8_t>(cursor[3]);
    if ((fourth & 0xC0) != 0x80) {
      ++cursor;
      return 0xFFFD;
    }
    const uint32_t codepoint =
        ((static_cast<uint32_t>(first) & 0x07) << 18) |
        ((static_cast<uint32_t>(second) & 0x3F) << 12) |
        ((static_cast<uint32_t>(third) & 0x3F) << 6) |
        (static_cast<uint32_t>(fourth) & 0x3F);
    cursor += 4;
    if (codepoint < 0x10000 || codepoint > 0x10FFFF) return 0xFFFD;
    return 0xFFFD;  // UI 字体只有 BMP；安全消费完整 4 字节序列
  }
  ++cursor;
  return 0xFFFD;
}

inline int16_t textWidth(const char* text) {
  int16_t width = 0;
  while (*text != '\0') {
    const uint16_t codepoint = nextCodepoint(text);
    width = static_cast<int16_t>(width + (codepoint < 0x80 ? kAsciiWidth : kGlyphWidth));
  }
  return width;
}

struct Line {
  const char* begin = nullptr;
  const char* end = nullptr;
};

// 取一行：按像素宽度贪心换行，'\n' / "\r\n" 强制换行；空字符串返回 false。
// 不修改入参，cursor 会移过换行符；空行（连续换行）也会作为一行返回。
inline bool nextLine(const char*& cursor, int16_t maxWidth, Line& line) {
  if (*cursor == '\0') return false;
  line.begin = cursor;
  int16_t width = 0;
  const char* p = cursor;
  while (*p != '\0') {
    const char* next = p;
    const uint16_t codepoint = nextCodepoint(next);
    if (codepoint == '\n' || codepoint == '\r') {
      line.end = p;
      if (codepoint == '\r' && *next == '\n') ++next;
      cursor = next;
      return true;
    }
    const int16_t charWidth = codepoint < 0x80 ? kAsciiWidth : kGlyphWidth;
    if (p != cursor && width + charWidth > maxWidth) break;
    width = static_cast<int16_t>(width + charWidth);
    p = next;
  }
  line.end = p;
  cursor = p;
  return true;
}

inline size_t lineCount(const char* text, int16_t maxWidth) {
  const char* cursor = text;
  Line line;
  size_t count = 0;
  while (nextLine(cursor, maxWidth, line)) ++count;
  return count;
}

}  // namespace ui_text
