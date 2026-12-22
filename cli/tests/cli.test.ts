import assert from "node:assert/strict";
import test from "node:test";

import { CliError } from "../src/errors.js";
import {
  MAX_API_KEYS,
  MAX_ROWS,
  MERGED_BALANCE_ROW,
  parseApiKeys,
  parseCliServerUrl,
  parseLoginProvider,
  parseRefreshInterval,
  parseRows,
  parseUtcOffset,
  run,
} from "../src/cli.js";

test("parses positive and negative UTC offsets", () => {
  assert.equal(parseUtcOffset("+08:00"), 480);
  assert.equal(parseUtcOffset("-05:30"), -330);
});

test("rejects invalid UTC offsets", () => {
  assert.throws(() => parseUtcOffset("+15:00"), CliError);
  assert.throws(() => parseUtcOffset("08:60"), CliError);
  assert.throws(() => parseUtcOffset("UTC+8"), CliError);
});


// 刷新间隔随行配置走（--rows 的 @interval），CLI 不再提供旧的全局间隔参数。
test("update no longer accepts refresh interval options", async () => {
  await assert.rejects(run(["update", "--interval", "5"]), /interval/);
  await assert.rejects(run(["update", "--interval-seconds", "50"]), /interval/);
});

test("accepts repeated, comma separated and newline separated API keys", () => {
  assert.deepEqual(parseApiKeys(["k1", "k2"], "--deepseek-key"), ["k1", "k2"]);
  assert.deepEqual(parseApiKeys(["k1,k2\nk3"], "--deepseek-key"), ["k1", "k2", "k3"]);
  assert.deepEqual(parseApiKeys([" k1 ", "k1"], "--deepseek-key"), ["k1"]);
  assert.deepEqual(parseApiKeys(undefined, "--openrouter-key"), []);
});

test("validates each API key list", () => {
  assert.throws(() => parseApiKeys([""], "--deepseek-key"), /不能为空/);
  assert.throws(() => parseApiKeys([" , "], "--openrouter-key"), /不能为空/);
  assert.throws(
    () => parseApiKeys(["a", "b", "c", "d", "e"], "--deepseek-key"),
    /最多支持 4 个/,
  );
  assert.equal(MAX_API_KEYS, 4);
  assert.throws(() => parseApiKeys(["k".repeat(129)], "--deepseek-key"), /128/);
  assert.doesNotThrow(() => parseApiKeys(["k".repeat(128)], "--deepseek-key"));
});

test("validates keys before resolving a serial port", async () => {
  await assert.rejects(
    run(["update", "--deepseek-key", "a,b,c,d,e"]),
    /最多支持 4 个/,
  );
});

// 屏幕行配置：与固件同一套语法，电脑侧先拦掉明显写错的写法。
test("normalizes rows config", () => {
  assert.equal(parseRows("chatgpt:7d,deepseek,openrouter"), "chatgpt:7d,deepseek,openrouter");
  assert.equal(parseRows(" chatgpt , deepseek "), "chatgpt,deepseek");
  assert.equal(parseRows("chatgpt:5h,chatgpt:7d,openrouter"), "chatgpt:5h,chatgpt:7d,openrouter");
  assert.equal(MAX_ROWS, 4);
  // 4 行是合法配置（第 4 行不再被拒）。
  assert.equal(
    parseRows("chatgpt:7d,antigravity:7d,deepseek,openrouter"),
    "chatgpt:7d,antigravity:7d,deepseek,openrouter",
  );
});

test("rejects malformed rows config", () => {
  const invalid = [
    "",
    ",",
    "chatgpt,",
    ",chatgpt",
    "chatgpt,,deepseek",
    "chatgpt:",
    "chatgpt:1d",
    "chatgpt:7d:5h",
    "antigravity:5h",
    "antigravity:3p",
    "antigravity:3p-1d",
    "deepseek:7d",
    "openrouter:5h",
    "openrouter+deepseek",
    "deepseek+openrouter:7d",
    "unknown",
    // 最多 4 行；5 项仍然拒绝。
    "chatgpt,deepseek,openrouter,claude,claude",
  ];
  for (const value of invalid) {
    assert.throws(() => parseRows(value), CliError, value);
  }
});

test("normalizes antigravity aliases in rows", () => {
  assert.equal(parseRows("gemini"), "antigravity");
  assert.equal(parseRows("agy:3p-5h"), "antigravity:3p-5h");
  assert.equal(parseRows("gemini:7d,agy:3p-7d"), "antigravity:7d,antigravity:3p-7d");
  assert.equal(parseRows("agy@30s"), "antigravity@30s");
});

test("supports antigravity Gemini and 3p windows", () => {
  assert.equal(parseRows("antigravity"), "antigravity");
  assert.equal(parseRows("antigravity:7d"), "antigravity:7d");
  assert.equal(parseRows("antigravity:3p-7d"), "antigravity:3p-7d");
  assert.equal(parseRows("antigravity:3p-5h"), "antigravity:3p-5h");
  assert.equal(
    parseRows("antigravity:7d,antigravity:3p-7d@30s,antigravity:3p-5h"),
    "antigravity:7d,antigravity:3p-7d@30s,antigravity:3p-5h",
  );
  assert.throws(() => parseRows("antigravity:5h"), /不支持 5h/);
});

test("accepts the merged deepseek+openrouter balance row", () => {
  assert.equal(MERGED_BALANCE_ROW, "deepseek+openrouter");
  assert.equal(parseRows("deepseek+openrouter"), "deepseek+openrouter");
  assert.equal(parseRows("deepseek+openrouter@50s"), "deepseek+openrouter@50s");
  assert.equal(
    parseRows("chatgpt:7d,deepseek+openrouter,antigravity:3p-7d,claude:5h"),
    "chatgpt:7d,deepseek+openrouter,antigravity:3p-7d,claude:5h",
  );
  assert.equal(parseRows("deepseek,deepseek+openrouter"), "deepseek,deepseek+openrouter");
});

test("rejects unsupported merged balance rows", () => {
  const invalid = [
    "openrouter+deepseek",
    "deepseek+deepseek",
    "deepseek+openrouter+deepseek",
    "deepseek+openrouter:7d",
    "deepseek+openrouter:5h",
    "deepseek+openrouter@9s",
    "DeepSeek+openrouter",
  ];
  for (const value of invalid) {
    assert.throws(() => parseRows(value), CliError, value);
  }
  assert.throws(
    () => parseRows("deepseek+openrouter,chatgpt,claude,antigravity,openrouter"),
    /最多 4 行/,
  );
});

test("validates rows before resolving a serial port", async () => {
  await assert.rejects(run(["update", "--rows", "deepseek:7d"]), /窗口/);
  await assert.rejects(run(["update", "--rows", ""]), /空项/);
});

// 合并余额行要求每个平台最多 1 个 key；CLI 只知道本次传入的 key。
test("rejects merged row with multiple keys for one platform before serial", async () => {
  await assert.rejects(
    run(["update", "--rows", "deepseek+openrouter", "--deepseek-key", "a,b"]),
    (error: unknown) =>
      error instanceof CliError &&
      /合并行 deepseek\+openrouter/.test(error.message) &&
      /每个平台最多 1 个 key/.test(error.message) &&
      /DeepSeek 提供了 2 个 key/.test(error.message),
  );
  await assert.rejects(
    run([
      "update",
      "--rows",
      "deepseek+openrouter@30s",
      "--openrouter-key",
      "a",
      "--openrouter-key",
      "b",
    ]),
    /OpenRouter 提供了 2 个 key/,
  );
  await assert.rejects(
    run([
      "update",
      "--rows",
      "deepseek+openrouter",
      "--deepseek-key",
      "a,b",
      "--openrouter-key",
      "c,d",
    ]),
    /DeepSeek 提供了 2 个 key、OpenRouter 提供了 2 个 key/,
  );
});

// 每行刷新间隔：默认窗口 10m、余额 50s，可用 @ 覆盖。
test("normalizes per-row refresh intervals", () => {
  assert.equal(parseRefreshInterval("30s"), 30);
  assert.equal(parseRefreshInterval("10m"), 600);
  assert.equal(parseRefreshInterval("1h"), 3600);
  assert.equal(parseRefreshInterval("10s"), 10);
  assert.equal(parseRefreshInterval("24h"), 86400);
  assert.equal(parseRows("chatgpt:7d@5m,deepseek@30s"), "chatgpt:7d@5m,deepseek@30s");
  assert.equal(parseRows("chatgpt, deepseek"), "chatgpt,deepseek");
  assert.equal(parseRows("chatgpt:7d@10s,deepseek@24h"), "chatgpt:7d@10s,deepseek@24h");
});

test("rejects out-of-range or malformed refresh intervals", () => {
  const invalid = ["", "5", "5x", "0s", "9s", "25h", "-5m", "5m30s", "1.5m"];
  for (const value of invalid) {
    assert.throws(() => parseRefreshInterval(value), CliError, value);
  }
  assert.throws(() => parseRows("chatgpt:7d@9s"), CliError);
  assert.throws(() => parseRows("deepseek@5m@30s"), CliError);
});

test("validates row intervals before resolving a serial port", async () => {
  await assert.rejects(run(["update", "--rows", "chatgpt:7d@9s"]), /10 秒/);
});

test("normalizes valid cli-server addresses", () => {
  assert.equal(parseCliServerUrl(""), "");
  assert.equal(parseCliServerUrl("http://192.168.50.10:8787"), "http://192.168.50.10:8787");
  assert.equal(parseCliServerUrl("http://192.168.50.10:8787/"), "http://192.168.50.10:8787");
  assert.equal(parseCliServerUrl("http://localhost"), "http://localhost:8787");
  assert.equal(parseCliServerUrl("http://my_host"), "http://my_host:8787");
  assert.equal(parseCliServerUrl("http://%65xample.local"), "http://example.local:8787");
  assert.equal(parseCliServerUrl("http://127.1"), "http://127.0.0.1:8787");
  assert.equal(parseCliServerUrl("http://例子.测试"), "http://xn--fsqu00a.xn--0zwm56d:8787");
  assert.equal(parseCliServerUrl("http://0x"), "http://0.0.0.0:8787");
  assert.equal(parseCliServerUrl("http://0x."), "http://0.0.0.0:8787");
  assert.equal(parseCliServerUrl("http://box1"), "http://box1:8787");
  assert.equal(parseCliServerUrl("http://127.0.0.1:80"), "http://127.0.0.1:80");
  assert.throws(() => parseCliServerUrl("http://127.0.0.1.."));
  assert.throws(() => parseCliServerUrl("http://foo.0x"));
  assert.equal(parseCliServerUrl("http://localhost:80"), "http://localhost:80");
  assert.equal(parseCliServerUrl("HTTP://Example.Local:8787/"), "http://example.local:8787");
});

test("rejects invalid cli-server addresses", () => {
  const invalid = [
    "https://host",
    "host:8787",
    "ftp://host",
    "http://host/path",
    "http://host?key=value",
    "http://host#fragment",
    "http://user@host",
    "http://host//",
    "http://host:",
    "http://host:0",
    "http://host:65536",
    "http://host:abc",
    "http://",
    "http://host name",
    " http://host",
    "http://host ",
    "http://[::1]:8787/",
    "http://host:000080",
    "http://host\\name",
    "http://[box]",
    "http://ho!st",
    `http://${"a".repeat(64)}`,
  ];
  for (const value of invalid) {
    assert.throws(() => parseCliServerUrl(value), CliError, value);
  }
});

test("validates cli-server before resolving a serial port", async () => {
  await assert.rejects(run(["update", "--cli-server", "https://host"]), /--cli-server/);
  await assert.rejects(run(["update", "--cli-server", "http://host/path"]), /--cli-server/);
});

test("lists cli-server in the update requirement hint", async () => {
  await assert.rejects(run(["update"]), /--cli-server/);
});

test("resolves login provider aliases", () => {
  assert.equal(parseLoginProvider("claude"), "claude");
  assert.equal(parseLoginProvider("chatgpt"), "chatgpt");
  assert.equal(parseLoginProvider("codex"), "chatgpt");
  assert.equal(parseLoginProvider("antigravity"), "antigravity");
  assert.equal(parseLoginProvider("gemini"), "antigravity");
  assert.equal(parseLoginProvider("agy"), "antigravity");
  assert.throws(() => parseLoginProvider("openai"), CliError);
});

test("rejects unknown login provider before resolving a serial port", async () => {
  await assert.rejects(run(["login", "--provider", "openai"]), /--provider/);
});
