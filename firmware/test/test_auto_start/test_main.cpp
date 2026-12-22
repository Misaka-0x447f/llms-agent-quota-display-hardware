#include <unity.h>
#include "../../src/auto_start.h"

using quota::AutoStartDecision;
using quota::AutoStartHistory;
using quota::AutoStartObservation;

void setUp() {}
void tearDown() {}

AutoStartObservation observation(uint32_t resetAt, float usedPercent, bool present = true,
                                 bool disabled = false) {
  AutoStartObservation value;
  value.present = present;
  value.resetAt = resetAt;
  value.usedPercent = usedPercent;
  value.disabled = disabled;
  return value;
}

// 窗口缺失：需要初始化，并清掉之前的 reset 历史。
void missing_window_needs_init() {
  AutoStartHistory history;
  history.haveLastReset = true;
  history.lastResetAt = 1000;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0, false), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_FALSE(history.haveLastReset);
}

// 1970/未知 resetTime：需要初始化。
void unknown_reset_needs_init() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_FALSE(history.haveLastReset);
}

void active_window_is_active() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 50), history, true, 500) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_TRUE(history.haveLastReset);
  TEST_ASSERT_EQUAL_UINT32(2000, history.lastResetAt);
}

// 已过期的 reset：时钟有效时需要初始化；时钟没同步时不凭 Unix 时间判断。
void expired_window_needs_init_with_clock() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(400, 100), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  AutoStartHistory noClock;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(400, 100), noClock, false, 0) ==
                   AutoStartDecision::kActive);
}

// 100% 剩余、reset 时间在连续抓取间后移：未开始的滚动窗口。
void full_rolling_window_triggers_on_reset_advance() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(1000, 0), history, true, 100) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 200) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_EQUAL_UINT32(2000, history.lastResetAt);
}

// 成功后仍观察到同一个 expired reset：flag 不能被 expired 分支清掉；reset 前进时
// 才消费并抑制，不能多触发一次 warmup。
void success_flag_survives_expired_until_reset_advances() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(400, 100), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  quota::recordAutoStartResult(history, true);
  TEST_ASSERT_TRUE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(400, 100), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_TRUE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(1000, 0), history, true, 500) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_FALSE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
}

// 成功后 reset 仍过期但时间戳前进：不算真正开始，不能提前消费 flag。
void success_flag_survives_expired_reset_that_advances() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(400, 100), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  quota::recordAutoStartResult(history, true);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(450, 100), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_TRUE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(1000, 0), history, true, 500) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_FALSE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
}

// missing 后首次看到的 reset 仍过期：同样不消费；之后首次可用 reset 才消费。
void success_flag_survives_missing_then_expired_first_reset() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0, false), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  quota::recordAutoStartResult(history, true);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(400, 100), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_TRUE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(1000, 0), history, true, 500) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_FALSE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
}

// 成功后仍未知 reset：flag 保留；第一次出现 reset 时消费但不触发。
void success_flag_survives_unknown_until_first_reset() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  quota::recordAutoStartResult(history, true);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_TRUE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 500) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_FALSE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(3000, 0), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
}

// 成功后仍缺失：flag 跨 missing 保留；第一次出现 reset 时消费。
void success_flag_survives_missing_until_first_reset() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0, false), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  quota::recordAutoStartResult(history, true);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0, false), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_TRUE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 500) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_FALSE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(3000, 0), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
}

// 失败不能沿用上一次成功的抑制标志；调用方用 recordAutoStartResult(false) 清掉。
void failed_attempt_clears_previous_success_flag() {
  AutoStartHistory history;
  quota::recordAutoStartResult(history, true);
  TEST_ASSERT_TRUE(history.ignoreNextRolling);
  quota::recordAutoStartResult(history, false);
  TEST_ASSERT_FALSE(history.ignoreNextRolling);
}

// 滚动触发失败后，同一 reset/100% 的后续抓取必须算「待重试」，不能把失败清掉。
void rolling_failure_stays_pending_until_reset_or_usage_changes() {
  TEST_ASSERT_TRUE(quota::autoStartRollingStillPending(true, true, 2000,
                                                       observation(2000, 0)));
  TEST_ASSERT_FALSE(quota::autoStartRollingStillPending(true, true, 2000,
                                                        observation(2000, 50)));
  TEST_ASSERT_FALSE(quota::autoStartRollingStillPending(true, true, 2000,
                                                        observation(3000, 0)));
  TEST_ASSERT_FALSE(quota::autoStartRollingStillPending(true, true, 2000,
                                                        observation(0, 0, false)));
  TEST_ASSERT_FALSE(quota::autoStartRollingStillPending(true, true, 2000,
                                                        observation(0, 0, false, true)));
  TEST_ASSERT_FALSE(quota::autoStartRollingStillPending(false, true, 2000,
                                                        observation(2000, 0)));
  TEST_ASSERT_FALSE(quota::autoStartRollingStillPending(true, false, 2000,
                                                        observation(2000, 0)));
}

// 判断原因必须能区分滚动触发，调用方据此保留「同 reset 仍待启动」的失败状态。
void reasons_distinguish_missing_unknown_expired_rolling_and_disabled() {
  AutoStartHistory history;
  quota::AutoStartReason reason = quota::AutoStartReason::kNone;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0, false), history, true, 500, &reason) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_TRUE(reason == quota::AutoStartReason::kMissing);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0), history, true, 500, &reason) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_TRUE(reason == quota::AutoStartReason::kUnknownReset);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(400, 100), history, true, 500, &reason) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_TRUE(reason == quota::AutoStartReason::kExpired);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(1000, 50), history, true, 500, &reason) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 500, &reason) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_TRUE(reason == quota::AutoStartReason::kRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0, false, true), history, true, 500,
                                            &reason) == AutoStartDecision::kActive);
  TEST_ASSERT_TRUE(reason == quota::AutoStartReason::kDisabled);
}

// 初始化成功后如果下一次观察 reset 还没动，flag 必须保留到真正前进的那次。
void ignore_next_rolling_waits_for_reset_advance() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(1000, 0), history, true, 100) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 200) ==
                   AutoStartDecision::kNeedsInit);
  history.ignoreNextRolling = true;
  // 上游还没反映初始化结果：reset 没动，仍是 100%，不能消费 flag。
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 300) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_TRUE(history.ignoreNextRolling);
  // 下一次真正前进：抑制这次滚动触发并消费 flag。
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(3000, 0), history, true, 400) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_FALSE(history.ignoreNextRolling);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(4000, 0), history, true, 500) ==
                   AutoStartDecision::kNeedsInit);
}

// 初始化成功后 reset 前进但已经有消耗，不再是滚动窗口；flag 仍应消费掉。
void ignore_next_rolling_consumed_when_reset_advances_with_usage() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(1000, 0), history, true, 100) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 200) ==
                   AutoStartDecision::kNeedsInit);
  history.ignoreNextRolling = true;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(3000, 50), history, true, 300) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_FALSE(history.ignoreNextRolling);
}

// disabled 的窗口（即使 present=false）不触发初始化。
void disabled_window_is_not_started() {
  AutoStartHistory history;
  history.haveLastReset = true;
  history.lastResetAt = 2000;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0, false, true), history, true, 500) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_FALSE(history.haveLastReset);
}

// 初始化成功后忽略下一次滚动变化，避免把「初始化本身让窗口开始」误判成滚动未开始。
void ignore_next_rolling_suppresses_one_advance() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(1000, 0), history, true, 100) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 0), history, true, 200) ==
                   AutoStartDecision::kNeedsInit);
  history.ignoreNextRolling = true;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(3000, 0), history, true, 300) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_FALSE(history.ignoreNextRolling);
  TEST_ASSERT_EQUAL_UINT32(3000, history.lastResetAt);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(4000, 0), history, true, 400) ==
                   AutoStartDecision::kNeedsInit);
}

// 不是 100% 剩余的窗口，即使 reset 变了也不按滚动未开始处理。
void not_full_window_reset_advance_does_not_trigger() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(1000, 50), history, true, 100) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(2000, 50), history, true, 200) ==
                   AutoStartDecision::kActive);
}

// 未知 reset 后重新观察到的固定 reset 不应立刻被判成滚动。
void unknown_reset_clears_history() {
  AutoStartHistory history;
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(1000, 0), history, true, 100) ==
                   AutoStartDecision::kActive);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(0, 0), history, true, 200) ==
                   AutoStartDecision::kNeedsInit);
  TEST_ASSERT_TRUE(quota::evaluateAutoStart(observation(500, 0), history, true, 300) ==
                   AutoStartDecision::kActive);
}

// 发送请求在等待中被串口配置打断：恢复发送前的观察历史，并保留发送冷却；
// 同一个滚动 reset 在冷却后仍必须重试，不能把这次触发丢掉，也不能写成失败。
void auto_start_cancel_restores_history_and_retries_after_cooldown() {
  quota::AutoStartRuntimeState state;
  state.history.haveLastReset = true;
  state.history.lastResetAt = 1000;
  const quota::AutoStartRuntimeState before = state;
  quota::AutoStartPlan plan =
      quota::advanceAutoStart(state, observation(2000, 0), true, 100, 1000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
  TEST_ASSERT_TRUE(plan.rollingTrigger);
  TEST_ASSERT_EQUAL_UINT32(2000, state.history.lastResetAt);

  quota::applyAutoStartCancel(state, before, 1000, 300000);
  TEST_ASSERT_EQUAL_UINT32(1000, state.history.lastResetAt);
  TEST_ASSERT_FALSE(state.failed);
  TEST_ASSERT_TRUE(state.awaitingObservation);
  TEST_ASSERT_EQUAL_UINT32(301000, state.cooldownUntilMs);

  plan = quota::advanceAutoStart(state, observation(2000, 0), true, 100, 2000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kWait);
  TEST_ASSERT_EQUAL_UINT32(2000, state.pendingRollingResetAt);
  plan = quota::advanceAutoStart(state, observation(2000, 0), true, 100, 301000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
  TEST_ASSERT_TRUE(plan.rollingTrigger);
}

// 等待返回后的提交判断：没有变化才提交；reset 优先于 cancel（已清空的状态不能
// 用旧快照恢复）。
void commit_decision_distinguishes_commit_reset_and_cancel() {
  using quota::AutoStartCommitDecision;
  TEST_ASSERT_TRUE(quota::autoStartCommitDecision(1, 1, 2, 2) ==
                   AutoStartCommitDecision::kCommit);
  TEST_ASSERT_TRUE(quota::autoStartCommitDecision(1, 2, 2, 2) ==
                   AutoStartCommitDecision::kReset);
  TEST_ASSERT_TRUE(quota::autoStartCommitDecision(1, 1, 2, 3) ==
                   AutoStartCommitDecision::kCancel);
  TEST_ASSERT_TRUE(quota::autoStartCommitDecision(1, 2, 2, 3) ==
                   AutoStartCommitDecision::kReset);
}

// 上一次失败重试在等待中被取消：恢复的失败状态可以让后续 active 清掉失败，但
// 不能因此提前清掉取消时留下的发送冷却，否则 300 秒内可能重复发送 warmup。
void auto_start_cancel_keeps_send_cooldown_after_previous_failure() {
  quota::AutoStartRuntimeState state;
  state.history.haveLastReset = true;
  state.history.lastResetAt = 1000;
  state.failed = true;
  state.failedForRolling = true;
  state.failedResetAt = 2000;
  state.awaitingObservation = true;
  state.cooldownUntilMs = 1000;  // 旧失败冷却已到期，准备重试
  const quota::AutoStartRuntimeState before = state;
  quota::AutoStartPlan plan =
      quota::advanceAutoStart(state, observation(2000, 0), true, 100, 2000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);

  quota::applyAutoStartCancel(state, before, 2000, 300000);
  TEST_ASSERT_TRUE(state.failed);
  TEST_ASSERT_TRUE(state.preserveCooldownAfterCancel);
  TEST_ASSERT_EQUAL_UINT32(302000, state.cooldownUntilMs);

  // active 观察清掉失败，但不能提前清掉取消时留下的发送冷却。
  plan = quota::advanceAutoStart(state, observation(2000, 50), true, 100, 3000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kClear);
  TEST_ASSERT_FALSE(state.failed);
  TEST_ASSERT_EQUAL_UINT32(302000, state.cooldownUntilMs);
  TEST_ASSERT_TRUE(state.preserveCooldownAfterCancel);

  // 冷却内再次 missing/expired 只能等待，到期后才允许重新发送。
  plan = quota::advanceAutoStart(state, observation(0, 0, false), true, 100, 4000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kWait);
  TEST_ASSERT_EQUAL_UINT32(302000, state.cooldownUntilMs);
  plan = quota::advanceAutoStart(state, observation(0, 0, false), true, 100, 302000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
}

// 取消留下的冷却和标志必须被真实发送结果清掉；成功/失败两条路径都要覆盖，
// 否则之后仍会错误地保留取消冷却或 pending 标记。
void auto_start_cancel_marker_is_cleared_by_real_result() {
  for (int attempt = 0; attempt < 2; ++attempt) {
    const bool success = attempt == 1;
    quota::AutoStartRuntimeState state;
    state.history.haveLastReset = true;
    state.history.lastResetAt = 1000;
    state.failed = true;
    state.failedForRolling = true;
    state.failedResetAt = 2000;
    state.awaitingObservation = true;
    state.cooldownUntilMs = 1000;
    const quota::AutoStartRuntimeState before = state;
    quota::AutoStartPlan plan =
        quota::advanceAutoStart(state, observation(2000, 0), true, 100, 2000);
    TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
    quota::applyAutoStartCancel(state, before, 2000, 300000);

    plan = quota::advanceAutoStart(state, observation(2000, 50), true, 100, 3000);
    TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kClear);
    plan = quota::advanceAutoStart(state, observation(3000, 0), true, 100, 4000);
    TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kWait);
    TEST_ASSERT_EQUAL_UINT32(3000, state.pendingRollingResetAt);
    plan = quota::advanceAutoStart(state, observation(3000, 0), true, 100, 302000);
    TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
    TEST_ASSERT_TRUE(plan.rollingTrigger);

    quota::applyAutoStartSend(state, success, observation(3000, 0), 302000, 300000,
                              plan.rollingTrigger);
    TEST_ASSERT_FALSE(state.preserveCooldownAfterCancel);
    TEST_ASSERT_EQUAL_UINT32(0, state.pendingRollingResetAt);
    TEST_ASSERT_TRUE(state.awaitingObservation);
    TEST_ASSERT_EQUAL(success, state.history.ignoreNextRolling);
  }
}

// 成功发送后，下一次有效 active 观察可以清失败，但不能清掉 5 分钟发送限流。
void state_machine_keeps_success_cooldown_across_active() {
  quota::AutoStartRuntimeState state;
  state.history.haveLastReset = true;
  state.history.lastResetAt = 1000;
  quota::AutoStartPlan plan =
      quota::advanceAutoStart(state, observation(2000, 0), true, 100, 1000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
  TEST_ASSERT_TRUE(plan.rollingTrigger);
  quota::applyAutoStartSend(state, true, observation(2000, 0), 1000, 300000,
                            plan.rollingTrigger);
  TEST_ASSERT_FALSE(state.failed);
  TEST_ASSERT_EQUAL_UINT32(301000, state.cooldownUntilMs);

  // 有效 active：失败清除，但成功后的限流保留。
  plan = quota::advanceAutoStart(state, observation(2000, 0), true, 100, 2000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kClear);
  TEST_ASSERT_EQUAL_UINT32(301000, state.cooldownUntilMs);

  // 5 分钟内窗口缺失：等待到限流结束，不发送。
  plan = quota::advanceAutoStart(state, observation(0, 0, false), true, 100, 3000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kWait);
  TEST_ASSERT_EQUAL_UINT32(301000, state.cooldownUntilMs);

  plan = quota::advanceAutoStart(state, observation(0, 0, false), true, 100, 301000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
}

// 失败后冷却期间观察到的新滚动 reset R2：截止时仍 R2 也必须发送一次。
void state_machine_retries_pending_rolling_reset_after_cooldown() {
  quota::AutoStartRuntimeState state;
  state.history.haveLastReset = true;
  state.history.lastResetAt = 1000;
  quota::AutoStartPlan plan =
      quota::advanceAutoStart(state, observation(2000, 0), true, 100, 1000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
  quota::applyAutoStartSend(state, false, observation(2000, 0), 1000, 300000,
                            plan.rollingTrigger);
  TEST_ASSERT_TRUE(state.failed);
  TEST_ASSERT_TRUE(state.failedForRolling);
  TEST_ASSERT_EQUAL_UINT32(2000, state.failedResetAt);

  // 冷却中 R2 前进：记 pending，等待。
  plan = quota::advanceAutoStart(state, observation(3000, 0), true, 100, 2000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kWait);
  TEST_ASSERT_EQUAL_UINT32(3000, state.pendingRollingResetAt);

  // 截止时仍 R2：不能因为“相对 lastReset 没前进”就判 active 丢掉。
  plan = quota::advanceAutoStart(state, observation(3000, 0), true, 100, 301000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
  TEST_ASSERT_TRUE(plan.rollingTrigger);
  quota::applyAutoStartSend(state, true, observation(3000, 0), 301000, 300000,
                            plan.rollingTrigger);
  TEST_ASSERT_FALSE(state.failed);
  TEST_ASSERT_EQUAL_UINT32(0, state.pendingRollingResetAt);
}

// pending 滚动 reset 在消耗发生/disabled/reset 变化后失效；active 清失败与限流。
void pending_rolling_is_dropped_on_usage_or_disabled() {
  quota::AutoStartRuntimeState state;
  state.history.haveLastReset = true;
  state.history.lastResetAt = 1000;
  quota::AutoStartPlan plan =
      quota::advanceAutoStart(state, observation(2000, 0), true, 100, 1000);
  quota::applyAutoStartSend(state, false, observation(2000, 0), 1000, 300000,
                            plan.rollingTrigger);
  plan = quota::advanceAutoStart(state, observation(3000, 0), true, 100, 2000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kWait);
  TEST_ASSERT_EQUAL_UINT32(3000, state.pendingRollingResetAt);
  plan = quota::advanceAutoStart(state, observation(3000, 50), true, 100, 3000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kClear);
  TEST_ASSERT_FALSE(state.failed);
  TEST_ASSERT_EQUAL_UINT32(0, state.pendingRollingResetAt);
}

// 成功发送后的等待同样参与来源失败排期；valid active 后才退出等待。
void source_failure_retry_helper_tracks_success_wait() {
  quota::AutoStartRuntimeState state;
  state.history.haveLastReset = true;
  state.history.lastResetAt = 1000;
  quota::AutoStartPlan plan =
      quota::advanceAutoStart(state, observation(2000, 0), true, 100, 1000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
  quota::applyAutoStartSend(state, true, observation(2000, 0), 1000, 300000,
                            plan.rollingTrigger);
  TEST_ASSERT_TRUE(state.awaitingObservation);
  TEST_ASSERT_EQUAL_UINT32(301000, quota::autoStartRetryCooldown(state));

  plan = quota::advanceAutoStart(state, observation(2000, 0), true, 100, 2000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kClear);
  TEST_ASSERT_FALSE(state.awaitingObservation);
  TEST_ASSERT_EQUAL_UINT32(0, quota::autoStartRetryCooldown(state));

  plan = quota::advanceAutoStart(state, observation(0, 0, false), true, 100, 3000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kWait);
  TEST_ASSERT_TRUE(state.awaitingObservation);
  TEST_ASSERT_EQUAL_UINT32(301000, quota::autoStartRetryCooldown(state));
}

// 成功冷却内、成功 flag 已消费后的新滚动 reset 也能进入 pending 并等待。
void success_cooldown_records_pending_rolling_after_success_flag() {
  quota::AutoStartRuntimeState state;
  state.history.haveLastReset = true;
  state.history.lastResetAt = 1000;
  quota::AutoStartPlan plan =
      quota::advanceAutoStart(state, observation(2000, 0), true, 100, 1000);
  quota::applyAutoStartSend(state, true, observation(2000, 0), 1000, 300000,
                            plan.rollingTrigger);
  // 成功 flag 抑制第一次前进（R2）；仍 active 并保留冷却。
  plan = quota::advanceAutoStart(state, observation(3000, 0), true, 100, 2000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kClear);
  TEST_ASSERT_FALSE(state.awaitingObservation);
  TEST_ASSERT_EQUAL_UINT32(301000, state.cooldownUntilMs);
  // 下一次前进（R3）触发，冷却内记为 pending。
  plan = quota::advanceAutoStart(state, observation(4000, 0), true, 100, 3000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kWait);
  TEST_ASSERT_TRUE(state.awaitingObservation);
  TEST_ASSERT_EQUAL_UINT32(4000, state.pendingRollingResetAt);
  plan = quota::advanceAutoStart(state, observation(4000, 0), true, 100, 301000);
  TEST_ASSERT_TRUE(plan.action == quota::AutoStartAction::kSend);
  TEST_ASSERT_TRUE(plan.rollingTrigger);
}

int main() {
  UNITY_BEGIN();
  RUN_TEST(missing_window_needs_init);
  RUN_TEST(unknown_reset_needs_init);
  RUN_TEST(active_window_is_active);
  RUN_TEST(expired_window_needs_init_with_clock);
  RUN_TEST(full_rolling_window_triggers_on_reset_advance);
  RUN_TEST(success_flag_survives_expired_until_reset_advances);
  RUN_TEST(success_flag_survives_expired_reset_that_advances);
  RUN_TEST(success_flag_survives_missing_then_expired_first_reset);
  RUN_TEST(success_flag_survives_unknown_until_first_reset);
  RUN_TEST(success_flag_survives_missing_until_first_reset);
  RUN_TEST(failed_attempt_clears_previous_success_flag);
  RUN_TEST(rolling_failure_stays_pending_until_reset_or_usage_changes);
  RUN_TEST(reasons_distinguish_missing_unknown_expired_rolling_and_disabled);
  RUN_TEST(ignore_next_rolling_waits_for_reset_advance);
  RUN_TEST(ignore_next_rolling_consumed_when_reset_advances_with_usage);
  RUN_TEST(disabled_window_is_not_started);
  RUN_TEST(ignore_next_rolling_suppresses_one_advance);
  RUN_TEST(auto_start_cancel_restores_history_and_retries_after_cooldown);
  RUN_TEST(auto_start_cancel_keeps_send_cooldown_after_previous_failure);
  RUN_TEST(auto_start_cancel_marker_is_cleared_by_real_result);
  RUN_TEST(commit_decision_distinguishes_commit_reset_and_cancel);
  RUN_TEST(state_machine_keeps_success_cooldown_across_active);
  RUN_TEST(state_machine_retries_pending_rolling_reset_after_cooldown);
  RUN_TEST(pending_rolling_is_dropped_on_usage_or_disabled);
  RUN_TEST(source_failure_retry_helper_tracks_success_wait);
  RUN_TEST(success_cooldown_records_pending_rolling_after_success_flag);
  RUN_TEST(not_full_window_reset_advance_does_not_trigger);
  RUN_TEST(unknown_reset_clears_history);
  return UNITY_END();
}
