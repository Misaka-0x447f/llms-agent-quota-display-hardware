#include <unity.h>
#include "../../src/antigravity_protocol.h"

void setUp() {}
void tearDown() {}

// 真实形状（protobuf JSON，小驼峰）：groups[].buckets[]，remainingFraction 是剩余比例。
const char* kSummary =
    R"({"groups":[)"
    R"({"displayName":"Gemini Models","buckets":[)"
    R"({"bucketId":"gemini-5h","window":"5h","remainingFraction":0.8,"resetTime":"2026-11-25T21:00:00Z"},)"
    R"({"bucketId":"gemini-weekly","window":"weekly","remainingFraction":0.37,"resetTime":"2026-11-30T08:00:00Z"})"
    R"(]},)"
    R"({"displayName":"Claude and GPT models","buckets":[)"
    R"({"bucketId":"3p-5h","window":"5h","remainingFraction":0.6,"resetTime":"2026-11-25T21:00:00Z"},)"
    R"({"bucketId":"3p-weekly","window":"weekly","remainingFraction":0.5,"resetTime":"2026-11-30T08:00:00Z"})"
    R"(]}]})";

// 每周桶映射成 7d 窗口：used = (1 - remaining) * 100，resetTime 换成 Unix 秒。
void weekly_bucket_becomes_seven_day_window() {
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(kSummary, snapshot));
  TEST_ASSERT_TRUE(snapshot.geminiSevenStatus == antigravity::BucketStatus::kValid);
  TEST_ASSERT_TRUE(snapshot.geminiSeven.present);
  TEST_ASSERT_EQUAL_FLOAT(63.0f, snapshot.geminiSeven.usedPercent);
  TEST_ASSERT_EQUAL_UINT32(7 * 86400, snapshot.geminiSeven.durationSeconds);
  TEST_ASSERT_EQUAL_UINT32(1796025600U, snapshot.geminiSeven.resetAt);  // 2026-11-30T08:00:00Z
  TEST_ASSERT_TRUE(snapshot.threePartySevenStatus == antigravity::BucketStatus::kValid);
  TEST_ASSERT_EQUAL_FLOAT(50.0f, snapshot.threePartySeven.usedPercent);
  TEST_ASSERT_TRUE(snapshot.threePartyFiveStatus == antigravity::BucketStatus::kValid);
  TEST_ASSERT_EQUAL_UINT32(5 * 3600, snapshot.threePartyFive.durationSeconds);
  TEST_ASSERT_EQUAL_FLOAT(40.0f, snapshot.threePartyFive.usedPercent);
  // gemini-5h 不是本产品读取的窗口，不影响上面三个产物。
}

// 3p（Claude/GPT）桶和 Gemini 桶分别解析，不再忽略。
void third_party_buckets_are_parsed_separately() {
  const char* json =
      R"({"groups":[{"buckets":[{"bucketId":"3p-weekly","window":"weekly",)"
      R"("remainingFraction":0.01,"resetTime":"2026-11-30T08:00:00Z"}]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.geminiSevenStatus == antigravity::BucketStatus::kMissing);
  TEST_ASSERT_TRUE(snapshot.threePartySevenStatus == antigravity::BucketStatus::kValid);
  TEST_ASSERT_EQUAL_FLOAT(99.0f, snapshot.threePartySeven.usedPercent);
}

// 分模型/分档位的 weekly 桶不能被当成组额度。
void model_specific_weekly_buckets_are_not_the_group_quota() {
  const char* json =
      R"({"groups":[{"buckets":[{"bucketId":"gemini-4-argon-weekly","window":"weekly",)"
      R"("remainingFraction":0.9,"resetTime":"2026-11-30T08:00:00Z"}]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.geminiSevenStatus == antigravity::BucketStatus::kMissing);
  TEST_ASSERT_TRUE(snapshot.threePartySevenStatus == antigravity::BucketStatus::kMissing);
  TEST_ASSERT_TRUE(snapshot.sawAnyBucket);
}

// 上游可能外包一层 {"response": {...}}，也可能回 snake_case。
void wrapped_and_snake_case_payloads_are_accepted() {
  const char* json =
      R"({"response":{"groups":[{"buckets":[{"bucket_id":"gemini-weekly",)"
      R"("remaining_fraction":0.5,"reset_time":"2026-11-30T08:00:00Z"},)"
      R"({"bucket_id":"3p-weekly","remaining_fraction":0.25,)"
      R"("reset_time":"2026-11-30T08:00:00Z"}]}]}})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_EQUAL_FLOAT(50.0f, snapshot.geminiSeven.usedPercent);
  TEST_ASSERT_EQUAL_FLOAT(75.0f, snapshot.threePartySeven.usedPercent);
}

// 只有 resetTime 没有 remainingFraction 的桶是「已耗尽」，不是未知。
void exhausted_bucket_without_fraction_counts_as_full_usage() {
  const char* json =
      R"({"groups":[{"buckets":[{"bucketId":"gemini-weekly",)"
      R"("resetTime":"2026-11-30T08:00:00Z"}]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.geminiSevenStatus == antigravity::BucketStatus::kValid);
  TEST_ASSERT_EQUAL_FLOAT(100.0f, snapshot.geminiSeven.usedPercent);
}

// 没有任何一个桶带重置时间时不能编造窗口。
void bucket_without_fraction_or_reset_is_not_a_window() {
  const char* json = R"({"groups":[{"buckets":[{"bucketId":"gemini-weekly"}]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.geminiSevenStatus == antigravity::BucketStatus::kInvalid);
  TEST_ASSERT_TRUE(snapshot.sawAnyBucket);
}

// 1970-01-01T00:00:00Z 是 agy 表示「窗口还没开始」的时间戳；按未知倒计时处理。
void unstarted_bucket_epoch_zero_is_unknown() {
  const char* json =
      R"({"groups":[{"buckets":[)"
      R"({"bucketId":"3p-5h","window":"5h","remainingFraction":1,)"
      R"("resetTime":"1970-01-01T00:00:00Z"},)"
      R"({"bucketId":"3p-weekly","window":"weekly","remainingFraction":1,)"
      R"("resetTime":"1970-01-01T00:00:00.000Z"}]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.threePartyFiveStatus == antigravity::BucketStatus::kValid);
  TEST_ASSERT_TRUE(snapshot.threePartyFive.present);
  TEST_ASSERT_EQUAL_UINT32(0, snapshot.threePartyFive.resetAt);
  TEST_ASSERT_EQUAL_FLOAT(0.0f, snapshot.threePartyFive.usedPercent);
  TEST_ASSERT_TRUE(snapshot.threePartySevenStatus == antigravity::BucketStatus::kValid);
  TEST_ASSERT_EQUAL_UINT32(0, snapshot.threePartySeven.resetAt);
}

// disabled 桶（通常是 3p weekly 用尽后 3p-5h 被禁用）不能显示成 100%。
void disabled_bucket_is_not_usable() {
  const char* json =
      R"({"groups":[{"buckets":[)"
      R"({"bucketId":"3p-weekly","remainingFraction":0,"resetTime":"2026-11-30T08:00:00Z"},)"
      R"({"bucketId":"3p-5h","disabled":true,"remainingFraction":1,"resetTime":"2026-11-25T21:00:00Z"})"
      R"(]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.threePartySevenStatus == antigravity::BucketStatus::kValid);
  TEST_ASSERT_EQUAL_FLOAT(100.0f, snapshot.threePartySeven.usedPercent);
  TEST_ASSERT_TRUE(snapshot.threePartyFiveStatus == antigravity::BucketStatus::kDisabled);
  TEST_ASSERT_FALSE(snapshot.threePartyFive.present);
  TEST_ASSERT_TRUE(snapshot.threePartyFive.disabled);
}

// 7d 桶也可能被上游标 disabled；它同样不能当成「窗口缺失」去触发自动开始。
void disabled_seven_day_bucket_is_marked_not_present() {
  const char* json =
      R"({"groups":[{"buckets":[)"
      R"({"bucketId":"gemini-weekly","disabled":true,"remainingFraction":1,"resetTime":"2026-11-30T08:00:00Z"},)"
      R"({"bucketId":"3p-weekly","remainingFraction":0.5,"resetTime":"2026-11-30T08:00:00Z"})"
      R"(]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.geminiSevenStatus == antigravity::BucketStatus::kDisabled);
  TEST_ASSERT_FALSE(snapshot.geminiSeven.present);
  TEST_ASSERT_TRUE(snapshot.geminiSeven.disabled);
  TEST_ASSERT_TRUE(snapshot.threePartySevenStatus == antigravity::BucketStatus::kValid);
}

// 一个响应里只出现部分窗口：其余窗口记为缺失，不影响已有的那组。
void snapshot_can_be_partial() {
  const char* json =
      R"({"groups":[{"buckets":[{"bucketId":"gemini-weekly",)"
      R"("remainingFraction":0.4,"resetTime":"2026-11-30T08:00:00Z"}]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.geminiSevenStatus == antigravity::BucketStatus::kValid);
  TEST_ASSERT_TRUE(snapshot.threePartySevenStatus == antigravity::BucketStatus::kMissing);
  TEST_ASSERT_TRUE(snapshot.threePartyFiveStatus == antigravity::BucketStatus::kMissing);
}

// 某个已知桶形状坏掉时记录 kInvalid，不拖累同一响应里的另一组。
void invalid_bucket_does_not_break_other_windows() {
  const char* json =
      R"({"groups":[{"buckets":[)"
      R"({"bucketId":"gemini-weekly","remainingFraction":1.4,"resetTime":"2026-11-30T08:00:00Z"},)"
      R"({"bucketId":"3p-weekly","remainingFraction":0.5,"resetTime":"2026-11-30T08:00:00Z"})"
      R"(]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.geminiSevenStatus == antigravity::BucketStatus::kInvalid);
  TEST_ASSERT_FALSE(snapshot.geminiSeven.present);
  TEST_ASSERT_TRUE(snapshot.threePartySevenStatus == antigravity::BucketStatus::kValid);
}

// 自动开始只关心已配置的 7d 窗口是否缺失；显式 disabled 不是缺失。
void missing_monitored_seven_day_is_detected() {
  antigravity::QuotaSnapshot snapshot;
  snapshot.geminiSevenStatus = antigravity::BucketStatus::kValid;
  snapshot.threePartySevenStatus = antigravity::BucketStatus::kMissing;
  TEST_ASSERT_TRUE(antigravity::missingMonitoredSevenDay(snapshot, false, true));
  TEST_ASSERT_FALSE(antigravity::missingMonitoredSevenDay(snapshot, true, false));
  snapshot.geminiSevenStatus = antigravity::BucketStatus::kMissing;
  snapshot.threePartySevenStatus = antigravity::BucketStatus::kValid;
  TEST_ASSERT_TRUE(antigravity::missingMonitoredSevenDay(snapshot, true, false));
  TEST_ASSERT_FALSE(antigravity::missingMonitoredSevenDay(snapshot, false, true));
  snapshot.geminiSevenStatus = antigravity::BucketStatus::kDisabled;
  TEST_ASSERT_FALSE(antigravity::missingMonitoredSevenDay(snapshot, true, false));
}

// 缺失回退只适用于没有配置 5h 的场景；配置了 5h 时缺失不能拿 7d 回退覆盖它。
void missing_seven_day_fallback_requires_no_configured_five_hour() {
  antigravity::QuotaSnapshot snapshot;
  snapshot.geminiSevenStatus = antigravity::BucketStatus::kMissing;
  snapshot.threePartySevenStatus = antigravity::BucketStatus::kValid;
  snapshot.threePartyFiveStatus = antigravity::BucketStatus::kMissing;
  TEST_ASSERT_TRUE(antigravity::missingSevenDayFallback(snapshot, true, false, false));
  TEST_ASSERT_FALSE(antigravity::missingSevenDayFallback(snapshot, true, false, true));
  snapshot.geminiSevenStatus = antigravity::BucketStatus::kValid;
  snapshot.threePartySevenStatus = antigravity::BucketStatus::kMissing;
  TEST_ASSERT_TRUE(antigravity::missingSevenDayFallback(snapshot, false, true, false));
  TEST_ASSERT_FALSE(antigravity::missingSevenDayFallback(snapshot, false, true, true));
}

// 单行监视时缺失也能由 CLI server 触发；坏桶、未配置 server 仍按原策略拒绝。
void snapshot_acceptance_covers_missing_7d_and_bad_buckets() {
  TEST_ASSERT_TRUE(antigravity::acceptAntigravitySnapshot(true, false, false, false, false));
  TEST_ASSERT_TRUE(antigravity::acceptAntigravitySnapshot(false, false, true, true, true));
  TEST_ASSERT_FALSE(antigravity::acceptAntigravitySnapshot(false, false, true, true, false));
  TEST_ASSERT_FALSE(antigravity::acceptAntigravitySnapshot(false, false, false, true, true));
  TEST_ASSERT_FALSE(antigravity::acceptAntigravitySnapshot(false, false, true, false, true));
  TEST_ASSERT_FALSE(antigravity::acceptAntigravitySnapshot(true, true, true, true, true));
  TEST_ASSERT_FALSE(antigravity::acceptAntigravitySnapshot(true, true, false, false, false));
}

// 结构上没有任何 bucket 才是解析失败；已出现但坏掉的桶要保留给源级策略。
void summaries_without_buckets_are_rejected() {
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_FALSE(antigravity::parseQuotaSummary("{not json", snapshot));
  TEST_ASSERT_FALSE(antigravity::parseQuotaSummary(R"({"groups":[]})", snapshot));
  TEST_ASSERT_FALSE(antigravity::parseQuotaSummary(R"({"groups":[{"buckets":[]}]})", snapshot));
}

// 坏桶证据不能被丢掉：即使只有一个桶且损坏，也要把 kInvalid 交给调用方。
void invalid_only_snapshot_is_preserved() {
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(
      R"({"groups":[{"buckets":[{"bucketId":"gemini-weekly","remainingFraction":1.4,)"
      R"("resetTime":"2026-11-30T08:00:00Z"}]}]})",
      snapshot));
  TEST_ASSERT_TRUE(snapshot.geminiSevenStatus == antigravity::BucketStatus::kInvalid);
  TEST_ASSERT_TRUE(snapshot.sawAnyBucket);
}

// 只出现被忽略的 gemini-5h 也算解析成功：配置了 CLI 的缺失 7d 仍可触发自动开始。
void ignored_bucket_supports_missing_seven_day_fallback() {
  const char* json =
      R"({"groups":[{"buckets":[{"bucketId":"gemini-5h","remainingFraction":1,)"
      R"("resetTime":"2026-11-30T08:00:00Z"}]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.sawAnyBucket);
  TEST_ASSERT_TRUE(snapshot.geminiSevenStatus == antigravity::BucketStatus::kMissing);
  TEST_ASSERT_TRUE(antigravity::missingSevenDayFallback(snapshot, true, false, false));
  TEST_ASSERT_TRUE(snapshot.anyUsableIgnoredBucket);
  TEST_ASSERT_TRUE(antigravity::acceptAntigravitySnapshot(false, false, true, true, true));
  TEST_ASSERT_FALSE(antigravity::acceptAntigravitySnapshot(false, false, false, true, true));
}

// 另一台主机报告已配置 7d 损坏时，缺失回退必须被拦住。
void missing_fallback_is_blocked_by_another_hosts_invalid() {
  antigravity::QuotaSnapshot missing;
  missing.geminiSevenStatus = antigravity::BucketStatus::kMissing;
  const uint32_t geminiInvalid = 1u << 0;
  TEST_ASSERT_TRUE(antigravity::missingFallbackBlockedByInvalid(geminiInvalid, missing, true,
                                                                 false, false));
  TEST_ASSERT_FALSE(antigravity::missingFallbackBlockedByInvalid(1u << 1, missing, true, false,
                                                                  false));
  missing.geminiSevenStatus = antigravity::BucketStatus::kValid;
  TEST_ASSERT_FALSE(antigravity::missingFallbackBlockedByInvalid(geminiInvalid, missing, true,
                                                                  false, false));
}

// 已配置的 3p-5h 被另一台主机报 kInvalid、best 缺失时，缺失阻断也必须覆盖它。
void missing_fallback_blocks_three_party_five_hour_invalid() {
  antigravity::QuotaSnapshot missing;
  missing.geminiSevenStatus = antigravity::BucketStatus::kValid;
  missing.threePartyFiveStatus = antigravity::BucketStatus::kMissing;
  TEST_ASSERT_TRUE(antigravity::missingFallbackBlockedByInvalid(
      1u << 2, missing, true, false, true));
  TEST_ASSERT_FALSE(antigravity::missingFallbackBlockedByInvalid(
      1u << 2, missing, true, false, false));
}

// 空字符串 bucketId 不是有效的启动依据，不能进入缺失回退。
void empty_bucket_id_does_not_support_fallback() {
  const char* json =
      R"({"groups":[{"buckets":[{"bucketId":"","disabled":true}]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_FALSE(antigravity::parseQuotaSummary(json, snapshot));
}

// ignored 桶只有桶 ID、没有可用内容时不能触发缺失回退。
void invalid_ignored_bucket_does_not_support_fallback() {
  const char* json =
      R"({"groups":[{"buckets":[{"bucketId":"gemini-5h"}]}]})";
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(json, snapshot));
  TEST_ASSERT_TRUE(snapshot.sawAnyBucket);
  TEST_ASSERT_FALSE(snapshot.anyUsableIgnoredBucket);
  TEST_ASSERT_TRUE(antigravity::missingSevenDayFallback(snapshot, true, false, false));
  TEST_ASSERT_FALSE(antigravity::acceptAntigravitySnapshot(false, false, true, true, false));
}

// 档位：paidTier 优先于 currentTier（免费账号也会报 currentTier=free-tier）。
void plan_prefers_paid_tier() {
  char plan[48] = {};
  TEST_ASSERT_TRUE(antigravity::parsePlan(
      R"({"currentTier":{"name":"Free"},"paidTier":{"name":"Google AI Pro"}})", plan,
      sizeof(plan)));
  TEST_ASSERT_EQUAL_STRING("Google AI Pro", plan);
  TEST_ASSERT_TRUE(antigravity::parsePlan(R"({"currentTier":{"name":"free-tier"}})", plan,
                                         sizeof(plan)));
  TEST_ASSERT_EQUAL_STRING("free-tier", plan);
  TEST_ASSERT_FALSE(antigravity::parsePlan(R"({"currentTier":{}})", plan, sizeof(plan)));
}

// 充值余额在 paidTier.availableCredits 里；creditAmount 是 int64，JSON 里是字符串。
void credits_are_converted_from_hundredths() {
  const char* json =
      R"({"paidTier":{"name":"Google AI Pro","availableCredits":[)"
      R"({"creditType":"GOOGLE_ONE_AI","creditAmount":"1234","minimumCreditAmountForUsage":"500"})"
      R"(]}})";
  antigravity::Credits credits;
  TEST_ASSERT_TRUE(antigravity::parseCredits(json, credits) ==
                   antigravity::CreditsStatus::kFound);
  TEST_ASSERT_TRUE(credits.present);
  TEST_ASSERT_EQUAL_FLOAT(12.34, credits.amount);
  TEST_ASSERT_EQUAL_FLOAT(5.0, credits.minimum);
}

// 只认 GOOGLE_ONE_AI；其它类型、缺字段、数字形式都要处理正确。
// 解析失败时调用方保留旧值，所以失败的用例用独立对象检查 present。
void credits_accept_numbers_and_ignore_other_types() {
  antigravity::Credits credits;
  TEST_ASSERT_TRUE(antigravity::parseCredits(
      R"({"paidTier":{"availableCredits":[{"creditType":"GOOGLE_ONE_AI","credit_amount":250,)"
      R"("minimum_credit_amount_for_usage":0}]}})",
      credits) == antigravity::CreditsStatus::kFound);
  TEST_ASSERT_EQUAL_FLOAT(2.5, credits.amount);
  TEST_ASSERT_EQUAL_FLOAT(0.0, credits.minimum);
  // 合法响应里只有别的币种：明确「没有这一项」，调用方要清空旧值。
  antigravity::Credits other;
  TEST_ASSERT_TRUE(antigravity::parseCredits(
      R"({"paidTier":{"availableCredits":[{"creditType":"OTHER","creditAmount":"99"}]}})",
      other) == antigravity::CreditsStatus::kAbsent);
  TEST_ASSERT_FALSE(other.present);
  antigravity::Credits empty;
  TEST_ASSERT_TRUE(antigravity::parseCredits(R"({"paidTier":{}})", empty) ==
                   antigravity::CreditsStatus::kAbsent);
  TEST_ASSERT_FALSE(empty.present);
  // 响应本身无效（空/截断/金额坏掉）：调用方要保留旧值，不能当成「没有余额」。
  antigravity::Credits invalid;
  TEST_ASSERT_TRUE(antigravity::parseCredits("", invalid) ==
                   antigravity::CreditsStatus::kInvalid);
  TEST_ASSERT_TRUE(antigravity::parseCredits("{\"paidTier\":", invalid) ==
                   antigravity::CreditsStatus::kInvalid);
  TEST_ASSERT_TRUE(antigravity::parseCredits(
      R"({"paidTier":{"availableCredits":[{"creditType":"GOOGLE_ONE_AI","creditAmount":"oops"}]}})",
      invalid) == antigravity::CreditsStatus::kInvalid);
  TEST_ASSERT_FALSE(invalid.present);
  // 字段在但类型错（paidTier 是数组、列表里混进 null）也是坏响应，
  // 不能当成「明确没有余额」而清掉上一次的真实金额。
  antigravity::Credits wrongTier;
  TEST_ASSERT_TRUE(antigravity::parseCredits(R"({"paidTier":[]})", wrongTier) ==
                   antigravity::CreditsStatus::kInvalid);
  TEST_ASSERT_TRUE(antigravity::parseCredits(
      R"({"paidTier":{"availableCredits":[null]}})", wrongTier) ==
                   antigravity::CreditsStatus::kInvalid);
  // 坏包装同样不能算「没有余额」。
  TEST_ASSERT_TRUE(antigravity::parseCredits(R"({"response":[]})", wrongTier) ==
                   antigravity::CreditsStatus::kInvalid);
  TEST_ASSERT_FALSE(wrongTier.present);
}

// 真实响应里「余额 0」只有 minimum：按 0 处理；两个字段都缺或显式 null 不算。
void zero_balance_is_recognised_only_with_a_minimum() {
  antigravity::Credits credits;
  TEST_ASSERT_TRUE(antigravity::parseCredits(
      R"({"paidTier":{"availableCredits":[{"creditType":"GOOGLE_ONE_AI",)"
      R"("minimumCreditAmountForUsage":"50"}]}})",
      credits) == antigravity::CreditsStatus::kFound);
  TEST_ASSERT_TRUE(credits.present);
  TEST_ASSERT_EQUAL_FLOAT(0.0, credits.amount);
  TEST_ASSERT_EQUAL_FLOAT(0.5, credits.minimum);

  // 只有 creditType：形状不认识，保留旧值。
  antigravity::Credits bare;
  TEST_ASSERT_TRUE(antigravity::parseCredits(
      R"({"paidTier":{"availableCredits":[{"creditType":"GOOGLE_ONE_AI"}]}})", bare) ==
                   antigravity::CreditsStatus::kInvalid);

  // 显式 null 的 amount、没有 minimum：同样是坏数据。
  antigravity::Credits nullAmount;
  TEST_ASSERT_TRUE(antigravity::parseCredits(
      R"({"paidTier":{"availableCredits":[{"creditType":"GOOGLE_ONE_AI","creditAmount":null}]}})",
      nullAmount) == antigravity::CreditsStatus::kInvalid);

  // 坏响应不能覆盖已有的非零余额（解析失败时调用方保留旧值）。
  antigravity::Credits previous;
  previous.present = true;
  previous.amount = 12.34;
  TEST_ASSERT_TRUE(antigravity::parseCredits(
      R"({"paidTier":{"availableCredits":[{"creditType":"GOOGLE_ONE_AI"}]}})", previous) ==
                   antigravity::CreditsStatus::kInvalid);
  TEST_ASSERT_TRUE(previous.present);
  TEST_ASSERT_EQUAL_FLOAT(12.34, previous.amount);
}

// 切换条件：只有周额度用尽才切到充值余额（余额低于 minimum 不再触发切换）。
void overage_switches_only_on_exhaustion() {
  antigravity::QuotaSnapshot snapshot;
  TEST_ASSERT_TRUE(antigravity::parseQuotaSummary(kSummary, snapshot));
  antigravity::RateWindow seven = snapshot.geminiSeven;
  antigravity::Credits credits;
  // 还有 37% 额度，也没有充值余额信息：正常显示百分比。
  TEST_ASSERT_FALSE(antigravity::overageMode(seven, credits));

  // 余额低于门槛但额度还有 37%：**不切换**（用户 2026-11-25 撤回该规则）。
  credits.present = true;
  credits.amount = 0.0;
  credits.minimum = 5.0;
  TEST_ASSERT_FALSE(antigravity::overageMode(seven, credits));

  // 额度用尽：切到金额，不管余额多少。
  seven.usedPercent = 100.0f;
  TEST_ASSERT_TRUE(antigravity::overageMode(seven, credits));
  credits.amount = 50.0;
  TEST_ASSERT_TRUE(antigravity::overageMode(seven, credits));

  // 没有窗口数据时不做切换（这一行走占位符）。
  seven.present = false;
  TEST_ASSERT_FALSE(antigravity::overageMode(seven, credits));

  // 余额和门槛都不参与判断：只要额度还有剩余就不切。
  seven.present = true;
  seven.usedPercent = 10.0f;
  credits.minimum = 0;
  credits.amount = 0.0;
  TEST_ASSERT_FALSE(antigravity::overageMode(seven, credits));
}

// 切换阈值与屏幕取整一致：剩余 0.5% 仍显示 1%，不能已经切成余额。
void overage_threshold_matches_the_rounded_percent() {
  antigravity::RateWindow seven;
  seven.present = true;
  seven.usedPercent = 99.0f;  // 剩余 1%
  antigravity::Credits credits;
  TEST_ASSERT_FALSE(antigravity::overageMode(seven, credits));
  seven.usedPercent = 99.5f;  // 剩余 0.5%，屏幕上四舍五入是 1%，仍然不切
  TEST_ASSERT_FALSE(antigravity::overageMode(seven, credits));
  seven.usedPercent = 99.6f;  // 剩余 0.4%，显示 0%，切换
  TEST_ASSERT_TRUE(antigravity::overageMode(seven, credits));
  seven.usedPercent = 100.0f;
  TEST_ASSERT_TRUE(antigravity::overageMode(seven, credits));
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(weekly_bucket_becomes_seven_day_window);
  RUN_TEST(third_party_buckets_are_parsed_separately);
  RUN_TEST(model_specific_weekly_buckets_are_not_the_group_quota);
  RUN_TEST(wrapped_and_snake_case_payloads_are_accepted);
  RUN_TEST(exhausted_bucket_without_fraction_counts_as_full_usage);
  RUN_TEST(bucket_without_fraction_or_reset_is_not_a_window);
  RUN_TEST(unstarted_bucket_epoch_zero_is_unknown);
  RUN_TEST(disabled_bucket_is_not_usable);
  RUN_TEST(disabled_seven_day_bucket_is_marked_not_present);
  RUN_TEST(snapshot_can_be_partial);
  RUN_TEST(invalid_bucket_does_not_break_other_windows);
  RUN_TEST(missing_monitored_seven_day_is_detected);
  RUN_TEST(missing_seven_day_fallback_requires_no_configured_five_hour);
  RUN_TEST(snapshot_acceptance_covers_missing_7d_and_bad_buckets);
  RUN_TEST(summaries_without_buckets_are_rejected);
  RUN_TEST(invalid_only_snapshot_is_preserved);
  RUN_TEST(ignored_bucket_supports_missing_seven_day_fallback);
  RUN_TEST(missing_fallback_is_blocked_by_another_hosts_invalid);
  RUN_TEST(missing_fallback_blocks_three_party_five_hour_invalid);
  RUN_TEST(invalid_ignored_bucket_does_not_support_fallback);
  RUN_TEST(empty_bucket_id_does_not_support_fallback);
  RUN_TEST(plan_prefers_paid_tier);
  RUN_TEST(credits_are_converted_from_hundredths);
  RUN_TEST(credits_accept_numbers_and_ignore_other_types);
  RUN_TEST(zero_balance_is_recognised_only_with_a_minimum);
  RUN_TEST(overage_switches_only_on_exhaustion);
  RUN_TEST(overage_threshold_matches_the_rounded_percent);
  return UNITY_END();
}
