#pragma once

#ifdef ARDUINO
#include <U8g2lib.h>
#else
#include <u8g2.h>
#endif

#include <stdint.h>

#include "row_view.h"

// 合并余额行的绘制：左侧 `ds  123.45`、右侧 `or  45.67`，两组之间 space-between。
// 按用户 2026-12-22 的要求，右侧 or 组整体再右移 1px（屏幕最右一列会裁掉）；
// 位置计算在 row_view.h 的 mergedSecondSideX()。
// 标签 6×12（放不下时 5×8），金额 7×14（逐级缩到 6×12 / 5×8）。
// 与 window_render.h 一样用 u8g2 的 C API，固件和电脑端视觉验证脚本共用这一份代码。
namespace balance_render {

constexpr int16_t kLabelGap = 3;  // 标签（含 *）与金额之间

struct Side {
  const char* label = "";   // "ds" / "or"
  const char* amount = "--";  // 已格式化好的金额或 "--"
  bool stale = false;       // 标签后画 *
};

struct Input {
  Side sides[2];
};

struct Layout {
  const uint8_t* amountFont;
  const uint8_t* labelFont;
};

inline int16_t labelWidth(u8g2_t* u8g2, const Side& side, const uint8_t* font) {
  u8g2_SetFont(u8g2, font);
  int16_t width = static_cast<int16_t>(u8g2_GetStrWidth(u8g2, side.label));
  if (side.stale) width = static_cast<int16_t>(width + u8g2_GetStrWidth(u8g2, "*"));
  return width;
}

inline int16_t amountWidth(u8g2_t* u8g2, const Side& side, const uint8_t* font) {
  u8g2_SetFont(u8g2, font);
  return static_cast<int16_t>(u8g2_GetStrWidth(u8g2, side.amount));
}

inline int16_t sideWidth(u8g2_t* u8g2, const Side& side, const Layout& layout) {
  return static_cast<int16_t>(labelWidth(u8g2, side, layout.labelFont) + kLabelGap +
                              amountWidth(u8g2, side, layout.amountFont));
}

inline const Layout* chooseLayout(u8g2_t* u8g2, const Input& in) {
  static const Layout layouts[] = {
      {u8g2_font_7x14_tf, u8g2_font_6x12_tf},
      {u8g2_font_7x14_tf, u8g2_font_5x8_tf},
      {u8g2_font_6x12_tf, u8g2_font_6x12_tf},
      {u8g2_font_6x12_tf, u8g2_font_5x8_tf},
      {u8g2_font_5x8_tf, u8g2_font_5x8_tf},
  };
  const Layout* chosen = &layouts[sizeof(layouts) / sizeof(layouts[0]) - 1];
  for (const Layout& layout : layouts) {
    int16_t total = quota::kMergedMinSideGap;
    for (const Side& side : in.sides) {
      total = static_cast<int16_t>(total + sideWidth(u8g2, side, layout));
    }
    if (total <= quota::kRowWidth) {
      chosen = &layout;
      break;
    }
  }
  return chosen;
}

inline void drawSide(u8g2_t* u8g2, int16_t x, int16_t baseline, const Side& side,
                     const Layout& layout) {
  u8g2_SetFont(u8g2, layout.labelFont);
  const int16_t label = static_cast<int16_t>(u8g2_GetStrWidth(u8g2, side.label));
  u8g2_DrawStr(u8g2, static_cast<u8g2_uint_t>(x), static_cast<u8g2_uint_t>(baseline),
               side.label);
  if (side.stale) {
    u8g2_DrawStr(u8g2, static_cast<u8g2_uint_t>(x + label),
                 static_cast<u8g2_uint_t>(baseline), "*");
  }
  const int16_t labelAdvance =
      side.stale ? static_cast<int16_t>(label + u8g2_GetStrWidth(u8g2, "*")) : label;
  x = static_cast<int16_t>(x + labelAdvance + kLabelGap);
  u8g2_SetFont(u8g2, layout.amountFont);
  u8g2_DrawStr(u8g2, static_cast<u8g2_uint_t>(x), static_cast<u8g2_uint_t>(baseline),
               side.amount);
}

inline void drawMergedRow(u8g2_t* u8g2, int16_t baseline, const Input& in) {
  const Layout* layout = chooseLayout(u8g2, in);
  const int16_t firstWidth = sideWidth(u8g2, in.sides[0], *layout);
  const int16_t secondWidth = sideWidth(u8g2, in.sides[1], *layout);
  const int16_t secondX = quota::mergedSecondSideX(firstWidth, secondWidth);
  drawSide(u8g2, 0, baseline, in.sides[0], *layout);
  drawSide(u8g2, secondX, baseline, in.sides[1], *layout);
}

}  // namespace balance_render
