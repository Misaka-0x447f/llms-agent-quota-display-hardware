#pragma once

#include <cJSON.h>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>

#include "claude_protocol.h"

// Antigravity（Google Cloud Code）每周额度与充值余额（AI Credits）的解析。
//
// 只读接口（与 agy 自己的调用一致，均为 POST + Bearer）：
//   /v1internal:retrieveUserQuotaSummary  配额分组（bucket = gemini-weekly / 3p-weekly …）
//   /v1internal:loadCodeAssist            订阅档位 + paidTier.availableCredits（AI Credits 余额）
// 请求体是 `{}`，不需要 project：个人账号的 Gemini 组不依赖项目。
namespace antigravity {
using claude::RateWindow;

constexpr uint32_t kSevenDaySeconds = 7 * 86400;
constexpr uint32_t kFiveHourSeconds = 5 * 3600;
// 用户 2026-11-25 确认：100 credits = 1 美元，显示时直接 ÷100。
constexpr double kCreditsPerUsd = 100.0;

struct Credits {
  bool present = false;
  double amount = 0;   // 已换算成美元
  double minimum = 0;  // 低于它就不能再用于计费
};

// 响应可能被包一层 {"response": {...}}（不同通道的行为不同）。
inline const cJSON* unwrap(const cJSON* root) {
  if (!cJSON_IsObject(root)) return nullptr;
  const cJSON* wrapped = cJSON_GetObjectItemCaseSensitive(root, "response");
  return cJSON_IsObject(wrapped) ? wrapped : root;
}

// protobuf JSON 用小驼峰，部分通道回 snake_case；两种都接受。
inline const cJSON* field(const cJSON* object, const char* camel, const char* snake) {
  if (!cJSON_IsObject(object)) return nullptr;
  const cJSON* value = cJSON_GetObjectItemCaseSensitive(object, camel);
  if (value == nullptr && snake != nullptr) {
    value = cJSON_GetObjectItemCaseSensitive(object, snake);
  }
  return value;
}

inline bool number(const cJSON* value, double& out) {
  // int64 在 proto3 JSON 里是字符串（"25"），数字也接受。
  if (cJSON_IsNumber(value) && std::isfinite(value->valuedouble)) {
    out = value->valuedouble;
    return true;
  }
  if (!cJSON_IsString(value) || value->valuestring == nullptr) return false;
  char* end = nullptr;
  const double parsed = std::strtod(value->valuestring, &end);
  if (end == value->valuestring || (end != nullptr && *end != '\0') ||
      !std::isfinite(parsed)) {
    return false;
  }
  out = parsed;
  return true;
}

inline bool text(const cJSON* value, char* out, size_t size, const char* fallback = "") {
  const char* source = cJSON_IsString(value) && value->valuestring != nullptr
                           ? value->valuestring
                           : fallback;
  const size_t length = std::strlen(source);
  if (length + 1 > size) return false;
  std::memcpy(out, source, length + 1);
  return true;
}

// 单个配额桶的解析结果。上游对一个未开始/不可用的桶有两种信号：
// - resetTime 是 1970-01-01T00:00:00Z：窗口尚未开始，按「没有重置时间」处理；
// - disabled=true：该桶当前不计费（例如 3p weekly 用尽后 3p-5h 被禁用），
//   这一行应该显示占位而不是编造 100%。
enum class BucketStatus : uint8_t {
  kMissing,   // 响应里没有这个 bucketId
  kValid,     // 解析成功，可以用
  kDisabled,  // 上游明确 disabled，不能用
  kInvalid,   // bucket 存在但形状/数值非法
};

struct QuotaSnapshot {
  RateWindow geminiSeven;
  RateWindow threePartySeven;
  RateWindow threePartyFive;
  BucketStatus geminiSevenStatus = BucketStatus::kMissing;
  BucketStatus threePartySevenStatus = BucketStatus::kMissing;
  BucketStatus threePartyFiveStatus = BucketStatus::kMissing;
  // 响应里出现过至少一个 bucket（包括 gemini-5h/分模型桶等不跟踪的 id）。
  // 用于区分「结构失败」和「已解析但配置窗口缺失」，后者可由 CLI 服务器触发。
  bool sawAnyBucket = false;
  // 被忽略的桶（gemini-5h/分模型 weekly 等）至少有一个内容解析为 valid/disabled。
  // 只记录“存在 bucketId”不足以支持缺失回退，空壳/损坏的 ignored 桶不算可用。
  bool anyUsableIgnoredBucket = false;
};

// 1970-01-01T00:00:00Z（允许小数秒和 offset）在 agy 里表示窗口还没有开始。
inline bool zeroTimestamp(const char* text) {
  const char* prefix = "1970-01-01T00:00:00";
  if (text == nullptr || std::strncmp(text, prefix, 19) != 0) return false;
  const char* p = text + 19;
  if (*p == '.') {
    ++p;
    if (*p < '0' || *p > '9') return false;
    while (*p >= '0' && *p <= '9') {
      if (*p != '0') return false;
      ++p;
    }
  }
  return std::strcmp(p, "Z") == 0 || std::strcmp(p, "+00:00") == 0 ||
         std::strcmp(p, "-00:00") == 0;
}

// resetTime 缺失/null 或为 1970 都视为「未知」，返回 resetAt=0；其它非法格式失败。
inline bool parseResetTime(const cJSON* reset, uint32_t& out) {
  if (reset == nullptr || cJSON_IsNull(reset)) {
    out = 0;
    return true;
  }
  if (!cJSON_IsString(reset) || reset->valuestring == nullptr) return false;
  if (zeroTimestamp(reset->valuestring)) {
    out = 0;
    return true;
  }
  return claude::parseTimestamp(reset->valuestring, out);
}

// 单个配额桶 → 窗口。remainingFraction 是**剩余**比例；只有 resetTime 没有
// fraction 的桶表示「已耗尽」，按 100% 已用处理，而不是当成未知丢弃。
inline BucketStatus parseBucket(const cJSON* bucket, uint32_t durationSeconds, RateWindow& out) {
  if (!cJSON_IsObject(bucket)) return BucketStatus::kInvalid;
  const cJSON* disabled = field(bucket, "disabled", nullptr);
  if (disabled != nullptr && !cJSON_IsNull(disabled)) {
    if (!cJSON_IsBool(disabled)) return BucketStatus::kInvalid;
    if (cJSON_IsTrue(disabled)) {
      out = RateWindow{};
      out.disabled = true;
      out.durationSeconds = durationSeconds;
      return BucketStatus::kDisabled;
    }
  }
  const cJSON* reset = field(bucket, "resetTime", "reset_time");
  const cJSON* fraction = field(bucket, "remainingFraction", "remaining_fraction");
  RateWindow candidate;
  candidate.durationSeconds = durationSeconds;
  uint32_t resetAt = 0;
  if (!parseResetTime(reset, resetAt)) return BucketStatus::kInvalid;
  bool sawFraction = false;
  if (fraction != nullptr && !cJSON_IsNull(fraction)) {
    double value = 0;
    if (!number(fraction, value) || value < 0 || value > 1) return BucketStatus::kInvalid;
    candidate.usedPercent = static_cast<float>((1.0 - value) * 100.0);
    sawFraction = true;
  }
  if (!sawFraction) {
    // 没有剩余比例时，只有带重置时间的桶才有意义（= 已耗尽）。
    // 1970/缺失的 reset 不能当成「已耗尽」，也不能编造窗口。
    if (resetAt == 0) return BucketStatus::kInvalid;
    candidate.usedPercent = 100.0f;
  } else if (candidate.usedPercent < 0) {
    candidate.usedPercent = 0;
  } else if (candidate.usedPercent > 100) {
    candidate.usedPercent = 100;
  }
  candidate.present = true;
  candidate.resetAt = resetAt;
  out = candidate;
  return BucketStatus::kValid;
}

// 解析整个配额摘要：Gemini weekly、3p weekly、3p 5h 三个窗口独立记录。
// JSON/结构损坏、一个已知桶都没有或已知桶全非法时返回 false；某个桶
// 缺失/disabled 由调用方按已配置的窗口决定是否算失败。
inline bool parseQuotaSummary(const char* json, QuotaSnapshot& out) {
  cJSON* root = cJSON_ParseWithOpts(json, nullptr, true);
  if (root == nullptr) return false;
  const cJSON* body = unwrap(root);
  const cJSON* groups = field(body, "groups", nullptr);
  if (!cJSON_IsObject(body) || !cJSON_IsArray(groups)) {
    cJSON_Delete(root);
    return false;
  }
  QuotaSnapshot snapshot;
  const cJSON* group = nullptr;
  cJSON_ArrayForEach(group, groups) {
    const cJSON* buckets = field(group, "buckets", nullptr);
    if (!cJSON_IsArray(buckets)) continue;
    const cJSON* bucket = nullptr;
    cJSON_ArrayForEach(bucket, buckets) {
      const cJSON* id = field(bucket, "bucketId", "bucket_id");
      if (!cJSON_IsString(id) || id->valuestring == nullptr) continue;
      if (id->valuestring[0] == '\0') continue;
      snapshot.sawAnyBucket = true;
      if (std::strcmp(id->valuestring, "gemini-weekly") == 0) {
        if (snapshot.geminiSevenStatus == BucketStatus::kMissing) {
          snapshot.geminiSevenStatus =
              parseBucket(bucket, kSevenDaySeconds, snapshot.geminiSeven);
        }
      } else if (std::strcmp(id->valuestring, "3p-weekly") == 0) {
        if (snapshot.threePartySevenStatus == BucketStatus::kMissing) {
          snapshot.threePartySevenStatus =
              parseBucket(bucket, kSevenDaySeconds, snapshot.threePartySeven);
        }
      } else if (std::strcmp(id->valuestring, "3p-5h") == 0) {
        if (snapshot.threePartyFiveStatus == BucketStatus::kMissing) {
          snapshot.threePartyFiveStatus =
              parseBucket(bucket, kFiveHourSeconds, snapshot.threePartyFive);
        }
      } else {
        RateWindow ignored;
        const BucketStatus status = parseBucket(bucket, kSevenDaySeconds, ignored);
        if (status == BucketStatus::kValid || status == BucketStatus::kDisabled) {
          snapshot.anyUsableIgnoredBucket = true;
        }
      }
    }
  }
  cJSON_Delete(root);
  // JSON 合法且至少出现一个 bucket：保留每个已知桶的 kInvalid/kMissing 证据，
  // 由调用方按已配置窗口和源级策略决定接受/失败；没有任何 bucket 才是结构失败。
  // 这样一台主机报已配置桶损坏时，不会被另一台主机“缺失”的快照掩盖。
  if (!snapshot.sawAnyBucket) return false;
  out = snapshot;
  return true;
}

// 把响应里实际出现的 bucketId 摘出来（最多 4 个），用于排查「响应里没有
// gemini-weekly」这种失败：错误详情里带上它，比只说「缺少」可操作。
inline bool describeBuckets(const char* json, char* out, size_t size) {
  if (out == nullptr || size == 0) return false;
  out[0] = '\0';
  cJSON* root = cJSON_ParseWithOpts(json, nullptr, true);
  if (root == nullptr) {
    std::snprintf(out, size, "响应不是 JSON");
    return true;
  }
  const cJSON* body = unwrap(root);
  const cJSON* groups = field(body, "groups", nullptr);
  if (!cJSON_IsArray(groups)) {
    std::snprintf(out, size, "没有 groups");
    cJSON_Delete(root);
    return true;
  }
  size_t used = 0;
  int count = 0;
  const cJSON* group = nullptr;
  cJSON_ArrayForEach(group, groups) {
    const cJSON* buckets = field(group, "buckets", nullptr);
    if (!cJSON_IsArray(buckets)) continue;
    const cJSON* bucket = nullptr;
    cJSON_ArrayForEach(bucket, buckets) {
      const cJSON* id = field(bucket, "bucketId", "bucket_id");
      if (!cJSON_IsString(id) || id->valuestring == nullptr) continue;
      if (count > 0 && used < size) {
        out[used++] = ',';
      }
      if (used < size) {
        const int written = std::snprintf(out + used, size - used, "%s", id->valuestring);
        if (written > 0) used += static_cast<size_t>(written);
      }
      if (++count >= 4) break;
    }
    if (count >= 4) break;
  }
  if (count == 0) std::snprintf(out, size, "groups 里没有 bucketId");
  if (used >= size) out[size - 1] = '\0';
  cJSON_Delete(root);
  return true;
}

// 订阅档位：paidTier 优先（免费账号也会报 currentTier = free-tier）。
inline bool parseProject(const char* json, char* out, size_t size) {
  cJSON* root = cJSON_ParseWithOpts(json, nullptr, true);
  if (root == nullptr) return false;
  const cJSON* body = unwrap(root);
  const bool ok = text(field(body, "cloudaicompanionProject", "cloudaicompanion_project"), out,
                       size) && out[0] != '\0';
  cJSON_Delete(root);
  return ok;
}

inline bool parsePlan(const char* json, char* out, size_t size) {
  if (out == nullptr || size == 0) return false;
  cJSON* root = cJSON_ParseWithOpts(json, nullptr, true);
  if (root == nullptr) return false;
  const cJSON* body = unwrap(root);
  bool ok = false;
  const char* keys[] = {"paidTier", "currentTier"};
  const char* snakeKeys[] = {"paid_tier", "current_tier"};
  for (size_t i = 0; i < 2 && !ok; ++i) {
    const cJSON* tier = field(body, keys[i], snakeKeys[i]);
    if (cJSON_IsString(tier)) {
      ok = text(tier, out, size) && out[0] != '\0';
    } else if (cJSON_IsObject(tier)) {
      ok = text(field(tier, "name", nullptr), out, size) && out[0] != '\0';
    }
  }
  cJSON_Delete(root);
  return ok;
}

// 充值余额：paidTier.availableCredits[] 里 creditType == GOOGLE_ONE_AI 的那一项。
//
// 三态是必须的：调用方要区分「上游明确说没有余额」（清空旧值、屏幕显示 `--`）和
// 「这次响应无效」（保留旧值），否则一次截断的响应就会把真实余额抹掉。
enum class CreditsStatus : uint8_t {
  kAbsent,   // 合法响应，明确没有 GOOGLE_ONE_AI 项
  kFound,    // 拿到了可用的余额
  kInvalid,  // 响应本身无效（空/截断/不是对象/金额坏掉）
};

inline CreditsStatus parseCredits(const char* json, Credits& out) {
  cJSON* root = cJSON_ParseWithOpts(json, nullptr, true);
  if (root == nullptr) return CreditsStatus::kInvalid;
  if (!cJSON_IsObject(root)) {
    cJSON_Delete(root);
    return CreditsStatus::kInvalid;
  }
  const cJSON* wrapped = cJSON_GetObjectItemCaseSensitive(root, "response");
  if (wrapped != nullptr && !cJSON_IsObject(wrapped)) {
    // `{"response": []}` / `{"response": null}`：包装坏了，不能当成「明确没有余额」。
    cJSON_Delete(root);
    return CreditsStatus::kInvalid;
  }
  const cJSON* body = unwrap(root);
  if (!cJSON_IsObject(body)) {
    cJSON_Delete(root);
    return CreditsStatus::kInvalid;
  }
  const cJSON* tier = field(body, "paidTier", "paid_tier");
  if (tier != nullptr && !cJSON_IsNull(tier) && !cJSON_IsObject(tier)) {
    // `"paidTier": []` / `"paidTier": "x"`：字段在但类型错，属于坏响应，
    // 不能当成「明确没有余额」而清掉上一次的真实金额。
    cJSON_Delete(root);
    return CreditsStatus::kInvalid;
  }
  const cJSON* list = field(tier, "availableCredits", "available_credits");
  if (list != nullptr && !cJSON_IsNull(list) && !cJSON_IsArray(list)) {
    cJSON_Delete(root);
    return CreditsStatus::kInvalid;
  }
  CreditsStatus status = CreditsStatus::kAbsent;
  if (cJSON_IsArray(list)) {
    const cJSON* entry = nullptr;
    cJSON_ArrayForEach(entry, list) {
      if (!cJSON_IsObject(entry)) {
        // 列表里混进 null/字符串：坏响应，不当成「没有这一项」。
        status = CreditsStatus::kInvalid;
        break;
      }
      const cJSON* type = field(entry, "creditType", "credit_type");
      const char* creditType = cJSON_IsString(type) ? type->valuestring : "";
      if (std::strcmp(creditType, "GOOGLE_ONE_AI") != 0) continue;
      double amount = 0;
      double minimum = 0;
      bool hadAmount = false;
      const cJSON* amountValue = field(entry, "creditAmount", "credit_amount");
      if (amountValue != nullptr && !cJSON_IsNull(amountValue)) {
        if (!number(amountValue, amount) || amount < 0) {
          status = CreditsStatus::kInvalid;
          continue;
        }
        hadAmount = true;
      }
      // 真实响应里「余额 0」就是只给 minimum 不给 creditAmount。只有这种
      // （amount 缺失 + minimum 有效）才按 0 处理；两个字段都缺、或只有
      // creditType 的条目仍算坏数据，避免不认识的形状把已知余额清掉。
      bool hadMinimum = false;
      const cJSON* minimumValue =
          field(entry, "minimumCreditAmountForUsage", "minimum_credit_amount_for_usage");
      if (minimumValue != nullptr && !cJSON_IsNull(minimumValue)) {
        if (!number(minimumValue, minimum) || minimum < 0) {
          status = CreditsStatus::kInvalid;
          continue;
        }
        hadMinimum = true;
      }
      if (!hadAmount && !hadMinimum) {
        status = CreditsStatus::kInvalid;
        continue;
      }
      Credits candidate;
      candidate.present = true;
      candidate.amount = amount / kCreditsPerUsd;
      candidate.minimum = minimum / kCreditsPerUsd;
      out = candidate;
      status = CreditsStatus::kFound;
      break;
    }
  }
  cJSON_Delete(root);
  return status;
}

// 这一行是否该从「剩余百分比」切到「充值余额」：**只在周额度用尽时**（用户
// 2026-11-25 撤回「余额低于 minimum 也切换」的决定——那个规则会让没买 credits 的
// 账号永远看不到配速）。
// `credits` 不参与判断，只用于决定切过去之后显示什么；保留参数是为了让调用点
// 的语义清楚：这一行是因为额度耗尽才进入充值形态。
inline bool overageMode(const RateWindow& seven, const Credits& credits) {
  (void)credits;
  if (!seven.present) return false;
  // 与屏幕上的取整保持一致：剩余比例四舍五入到 0% 才切换。用 > 99.5 而不是
  // >= 99.5，避免「显示 1% 却已经显示余额」这种自相矛盾的帧。
  return seven.usedPercent > 99.5f;
}

// 自动开始只对已配置、被监视的 7d 窗口；判断这些窗口是否明确缺失。5h 不参与。
inline bool missingMonitoredSevenDay(const QuotaSnapshot& snapshot, bool monitorGeminiSeven,
                                     bool monitorThreePartySeven) {
  return (monitorGeminiSeven && snapshot.geminiSevenStatus == BucketStatus::kMissing) ||
         (monitorThreePartySeven && snapshot.threePartySevenStatus == BucketStatus::kMissing);
}

// 自动开始缺失回退：只在没有配置 3p-5h 时，才允许「7d 缺失但其他未配置桶可用」
// 的特殊接受。若还配置了 5h，缺失的 5h 也需要按源级数据异常处理，不能用 7d 的回退
// 把它的旧数据覆盖成空占位。
inline bool missingSevenDayFallback(const QuotaSnapshot& snapshot, bool monitorGeminiSeven,
                                    bool monitorThreePartySeven, bool monitorThreePartyFive) {
  return !monitorThreePartyFive &&
         missingMonitoredSevenDay(snapshot, monitorGeminiSeven, monitorThreePartySeven);
}

// 源级接受策略：任何已配置窗口损坏都让整源失败（保留旧值）；否则有可用窗口就
// 接受。只有一个已配置且被监视的 7d 窗口缺失、其他未配置桶可用时，只有配置了
// CLI 服务器才接受（用于触发自动开始；未配置桶的数据只证明响应可解析，不显示）。
// 源级失败：另一台主机已经报告某个已配置 7d 桶 kInvalid 时，不能用缺失回退把
// 它降格成“缺失”，也不能拿另一个通道的 7d 回退覆盖。
inline uint32_t missingConfiguredMask(const QuotaSnapshot& snapshot, bool monitorGeminiSeven,
                                      bool monitorThreePartySeven, bool monitorThreePartyFive) {
  uint32_t mask = 0;
  if (monitorGeminiSeven && snapshot.geminiSevenStatus == BucketStatus::kMissing) mask |= 1u << 0;
  if (monitorThreePartySeven && snapshot.threePartySevenStatus == BucketStatus::kMissing) {
    mask |= 1u << 1;
  }
  if (monitorThreePartyFive && snapshot.threePartyFiveStatus == BucketStatus::kMissing) {
    mask |= 1u << 2;
  }
  return mask;
}

inline bool missingFallbackBlockedByInvalid(uint32_t invalidConfiguredMask,
                                            const QuotaSnapshot& snapshot, bool monitorGeminiSeven,
                                            bool monitorThreePartySeven,
                                            bool monitorThreePartyFive) {
  return (invalidConfiguredMask &
          missingConfiguredMask(snapshot, monitorGeminiSeven, monitorThreePartySeven,
                                monitorThreePartyFive)) != 0;
}

inline bool acceptAntigravitySnapshot(bool usable, bool anyInvalid, bool cliServerConfigured,
                                      bool missingMonitored7d, bool usableUnconfigured) {
  return !anyInvalid &&
         (usable || (cliServerConfigured && missingMonitored7d && usableUnconfigured));
}

}  // namespace antigravity
