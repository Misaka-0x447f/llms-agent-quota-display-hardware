#pragma once

#include <stdint.h>

namespace quota {
// 自动开始 7d 窗口的判断（用户 2026-12-20）：只对 rows 中已配置的 7d 窗口使用。
// present=false、resetAt=0（含 agy 的 1970）、reset 已过期，或剩余 >=99.5% 且
// reset 时间比上次观察更晚（未开始的滚动窗口）都算需要初始化。
// 初始化成功后把 ignoreNextRolling 置 true，只抑制下一次「滚动变化」/ reset 真正
// 前进，而不是下一次观察：如果下一次观察的 reset 没动、仍 expired/unknown/missing，
// flag 保留；直到 reset 真正前进，或从无 reset 第一次出现 reset 时才消费。这样
// 不会把「初始化本身让窗口开始」误判成滚动未开始。
// disabled 的窗口不触发初始化（显示上仍按缺失画占位）。
struct AutoStartObservation {
  bool present = false;
  uint32_t resetAt = 0;
  float usedPercent = 0.0f;
  bool disabled = false;
};

struct AutoStartHistory {
  bool haveLastReset = false;
  uint32_t lastResetAt = 0;
  bool ignoreNextRolling = false;
};

enum class AutoStartDecision : uint8_t {
  kActive,
  kNeedsInit,
};

// 记录本次判断的原因，供调用方区分「滚动未开始」失败后下一次同 reset 的
// 观察不算真正 active，以及失败后是否要保持重试状态。
enum class AutoStartReason : uint8_t {
  kNone,
  kDisabled,
  kMissing,
  kUnknownReset,
  kExpired,
  kRolling,
};

inline AutoStartDecision evaluateAutoStart(const AutoStartObservation& observation,
                                           AutoStartHistory& history, bool clockValid,
                                           uint32_t nowEpoch,
                                           AutoStartReason* reason = nullptr) {
  if (reason != nullptr) *reason = AutoStartReason::kNone;
  // 上游明确 disabled：不触发、清历史。显示层仍按 present=false 画占位。
  if (observation.disabled) {
    history = AutoStartHistory{};
    if (reason != nullptr) *reason = AutoStartReason::kDisabled;
    return AutoStartDecision::kActive;
  }
  if (!observation.present) {
    const bool keepIgnore = history.ignoreNextRolling;
    history = AutoStartHistory{};
    history.ignoreNextRolling = keepIgnore;
    if (reason != nullptr) *reason = AutoStartReason::kMissing;
    return AutoStartDecision::kNeedsInit;
  }
  const bool hadIgnore = history.ignoreNextRolling;
  const bool hadLastReset = history.haveLastReset;
  const bool fullRemaining = observation.usedPercent <= 0.5f;
  const bool resetAdvanced = hadLastReset && observation.resetAt != 0 &&
                             observation.resetAt > history.lastResetAt;
  const bool unknownReset = observation.resetAt == 0;
  const bool expired =
      clockValid && observation.resetAt != 0 && observation.resetAt <= nowEpoch;
  // 成功初始化后的 flag 只在一次真正可用（非 expired/unknown）的 reset 前进，或
  // 从 missing/unknown 第一次出现可用 reset 时消费；仍 expired 的 reset 即使时间戳
  // 前进也不算窗口真正开始，不能提前消费，否则之后首次可用前进会再次触发。
  if (hadIgnore && !unknownReset && !expired && (resetAdvanced || !hadLastReset)) {
    history.ignoreNextRolling = false;
  }
  const bool wouldRoll = resetAdvanced && fullRemaining && !hadIgnore;
  if (observation.resetAt != 0) {
    history.haveLastReset = true;
    history.lastResetAt = observation.resetAt;
  } else {
    history.haveLastReset = false;
    history.lastResetAt = 0;
  }
  if (reason != nullptr) {
    if (unknownReset) {
      *reason = AutoStartReason::kUnknownReset;
    } else if (expired) {
      *reason = AutoStartReason::kExpired;
    } else if (wouldRoll) {
      *reason = AutoStartReason::kRolling;
    }
  }
  return (unknownReset || expired || wouldRoll) ? AutoStartDecision::kNeedsInit
                                                : AutoStartDecision::kActive;
}

// 初始化请求结果落定时更新「抑制下一次滚动」标志：成功才抑制；失败必须清掉，
// 否则上一次成功留下的标志会压住失败后的首次重试。
inline void recordAutoStartResult(AutoStartHistory& history, bool success) {
  history.ignoreNextRolling = success;
}

// 滚动窗口的 warmup 失败后，下一次抓到「同一 reset、仍 100%」不能直接当成
// active 把失败和重试期限清掉；它可能只是上游还没反映初始化结果。只有
// reset 变化、出现消耗、disable 或缺失时才不再按这个待重试状态处理。
inline bool autoStartRollingStillPending(bool failed, bool failedForRolling,
                                         uint32_t failedResetAt,
                                         const AutoStartObservation& observation) {
  return failed && failedForRolling && observation.present && !observation.disabled &&
         observation.usedPercent <= 0.5f && observation.resetAt != 0 &&
         observation.resetAt == failedResetAt;
}

// 一次 POST 成功后，有效 active 观察可以去清除失败状态，但不能把成功发送留下的
// 5 分钟限流清掉。cooldownUntilMs 同时承担失败重试和任何已发送 POST 后的发送限流；
// pendingRollingResetAt 记录在限流期间观察到、尚未发送的滚动 reset。
struct AutoStartRuntimeState {
  AutoStartHistory history;
  bool failed = false;
  bool failedForRolling = false;
  uint32_t failedResetAt = 0;
  uint32_t cooldownUntilMs = 0;
  uint32_t pendingRollingResetAt = 0;
  // 已发送（成功或失败）或在冷却中等待下一次观察的目标。来源抓取失败时它也必须
  // 参与重试排期，否则成功发送后的立即重抓/冷却到期抓取失败会被常规退避拖后。
  bool awaitingObservation = false;
  // 取消等待留下的发送冷却：即使之前有 failed，也不能被下一次 active 观察提前清掉，
  // 否则同一批已发出的初始化请求可能在冷却内被重复发送。
  bool preserveCooldownAfterCancel = false;
};

inline bool autoStartPendingRollingMatches(uint32_t pendingResetAt,
                                           const AutoStartObservation& observation) {
  return pendingResetAt != 0 && observation.present && !observation.disabled &&
         observation.usedPercent <= 0.5f && observation.resetAt != 0 &&
         observation.resetAt == pendingResetAt;
}

enum class AutoStartAction : uint8_t {
  kClear,  // 失败状态已清除（成功冷却可能仍在）
  kWait,   // 仍受限流/重试期限，来源 due 要压到 cooldownUntilMs
  kSend,   // 可以发送 /warmup
};

// 等待 /warmup 返回后，串口等待期间可能已经重置了目标状态（reset）或仅取消了
// 当前请求（cancel）。reset 优先：目标状态已被清空时不能恢复旧快照。
enum class AutoStartCommitDecision : uint8_t {
  kCommit,
  kReset,
  kCancel,
};

inline AutoStartCommitDecision autoStartCommitDecision(uint32_t resetBefore,
                                                       uint32_t resetAfter,
                                                       uint32_t cancelBefore,
                                                       uint32_t cancelAfter) {
  if (resetAfter != resetBefore) return AutoStartCommitDecision::kReset;
  if (cancelAfter != cancelBefore) return AutoStartCommitDecision::kCancel;
  return AutoStartCommitDecision::kCommit;
}

struct AutoStartPlan {
  AutoStartAction action = AutoStartAction::kClear;
  bool rollingTrigger = false;
};

// 生产状态迁移：更新历史、失败/冷却/延期滚动状态，决定清失败、等冷却还是发送。
// 网络 POST 由调用方执行；结果用 applyAutoStartSend() 落状态。
inline AutoStartPlan advanceAutoStart(AutoStartRuntimeState& state,
                                      const AutoStartObservation& observation,
                                      bool clockValid, uint32_t nowEpoch, uint32_t nowMs) {
  AutoStartPlan plan;
  const bool pendingMatches =
      autoStartPendingRollingMatches(state.pendingRollingResetAt, observation);
  if (!pendingMatches) state.pendingRollingResetAt = 0;
  AutoStartReason reason = AutoStartReason::kNone;
  const AutoStartDecision decision =
      evaluateAutoStart(observation, state.history, clockValid, nowEpoch, &reason);
  const bool stillPendingRolling = autoStartRollingStillPending(
      state.failed, state.failedForRolling, state.failedResetAt, observation);
  const bool cooldownActive =
      state.cooldownUntilMs != 0 &&
      static_cast<int32_t>(nowMs - state.cooldownUntilMs) < 0;
  if (decision == AutoStartDecision::kActive && !stillPendingRolling && !pendingMatches) {
    const bool hadFailure = state.failed;
    state.failed = false;
    state.failedForRolling = false;
    state.failedResetAt = 0;
    state.pendingRollingResetAt = 0;
    state.awaitingObservation = false;
    // 失败重试期限随失败状态清除；成功发送后的限流保留到自然到期。
    // 取消等待留下的发送限流例外：即使 hadFailure，也要保留到自然到期。
    if (!cooldownActive || (hadFailure && !state.preserveCooldownAfterCancel)) {
      state.cooldownUntilMs = 0;
      state.preserveCooldownAfterCancel = false;
    }
    plan.action = AutoStartAction::kClear;
    return plan;
  }
  if (cooldownActive) {
    state.awaitingObservation = true;
    // 冷却期间新看到的滚动 reset 必须单独记下：evaluateAutoStart 已经把它写进
    // lastResetAt，截止时再看同一个 reset 不会再次“前进”，不能因此丢掉 warmup。
    if (decision == AutoStartDecision::kNeedsInit && reason == AutoStartReason::kRolling) {
      state.pendingRollingResetAt = observation.resetAt;
    }
    plan.action = AutoStartAction::kWait;
    return plan;
  }
  plan.rollingTrigger =
      (decision == AutoStartDecision::kNeedsInit && reason == AutoStartReason::kRolling) ||
      stillPendingRolling || pendingMatches;
  plan.action = AutoStartAction::kSend;
  return plan;
}

// 来源失败时，仍可能需要自动开始观察的目标取其冷却截止参与排期。
inline uint32_t autoStartRetryCooldown(const AutoStartRuntimeState& state) {
  return (state.failed || state.awaitingObservation) ? state.cooldownUntilMs : 0;
}

inline void applyAutoStartSend(AutoStartRuntimeState& state, bool success,
                               const AutoStartObservation& observation, uint32_t nowMs,
                               uint32_t cooldownMs, bool rollingTrigger) {
  state.pendingRollingResetAt = 0;
  state.awaitingObservation = true;
  state.preserveCooldownAfterCancel = false;
  if (success) {
    state.failed = false;
    state.failedForRolling = false;
    state.failedResetAt = 0;
    recordAutoStartResult(state.history, true);
  } else {
    state.failed = true;
    state.failedForRolling = rollingTrigger;
    state.failedResetAt = observation.resetAt;
    recordAutoStartResult(state.history, false);
  }
  state.cooldownUntilMs = nowMs + cooldownMs;
}

// 请求已经发出，但等待被串口配置/登录打断：调用方应恢复发送前的状态，撤销
// advanceAutoStart() 提前提交的观察历史，并留下发送冷却等待下一次观察。
// 这不是失败，不设置 failed；awaitingObservation 让来源失败退避也考虑这个冷却。
inline void applyAutoStartCancel(AutoStartRuntimeState& state,
                                 const AutoStartRuntimeState& before, uint32_t nowMs,
                                 uint32_t cooldownMs) {
  state = before;
  state.awaitingObservation = true;
  state.cooldownUntilMs = nowMs + cooldownMs;
  state.preserveCooldownAfterCancel = true;
}
}  // namespace quota
