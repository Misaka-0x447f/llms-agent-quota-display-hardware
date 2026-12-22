#!/usr/bin/env -S node --import tsx

import { parseArgs } from "node:util";

import open from "open";

import { AbortError, CliError, DeviceError, OAuthError } from "./errors.js";
import { loadGoogleClient } from "./antigravity-client.js";
import { claudeBrowserLogin } from "./claude-oauth.js";
import { googleBrowserLogin } from "./google-oauth.js";
import { browserLogin } from "./oauth.js";
import { readHidden } from "./prompt.js";
import { assertPortAccessible, requestDevice, resolvePort } from "./serial-link.js";

type Command = "update" | "login" | "list" | "fetchNow" | "erase";

const HELP = `ESP32-C3 额度屏配置工具

用法：
  codex-quota-device update    [选项]
  codex-quota-device login     [选项]
  codex-quota-device list
  codex-quota-device fetchNow
  codex-quota-device erase

update 选项（至少指定一个；未指定的参数保持设备原值不变）：
  --ssid SSID           更新 Wi-Fi 名称（改 SSID 而未给 --password 时会交互提示密码）
  --password PASSWORD   更新 Wi-Fi 密码
  --deepseek-key KEY     更新 DeepSeek 余额 key；可重复或用逗号分隔，最多 4 个
  --openrouter-key KEY   更新 OpenRouter 余额 key；可重复或用逗号分隔，最多 4 个
  --utc-offset +HH:MM   更新时区偏移
  --rows "chatgpt:7d,deepseek,openrouter"
                        配置屏幕显示哪些行、顺序、窗口和刷新间隔（最多 4 行）：
                        来源可以是 chatgpt / claude / antigravity / deepseek /
                        openrouter；gemini、agy 是 antigravity 的别名。
                        chatgpt、claude 可加 :7d 或 :5h；antigravity 可加
                        :7d（Gemini，省略窗口时默认）或 :3p-7d / :3p-5h
                        （Claude/GPT，两个额度池可同时上屏）；余额来源不写窗口。
                        合并余额行写 deepseek+openrouter（固定组合与顺序、不能带
                        窗口），要求每个平台最多 1 个 key，占一行并受 4 行上限约束。
                        每行可用 @间隔 覆盖默认节奏（10s～24h，如 @30s / @5m，
                        默认窗口 10m、余额 50s）。没列出的来源不再抓取，
                        但凭据保留在设备里。
  --cli-server URL      设置用于自动开始 7d 窗口的 CLI 服务器地址（不做鉴权），
                        格式为 http://host[:port]（省略端口默认 8787），不能带路径、
                        查询、fragment 或用户信息；末尾 / 会被规范化去掉。传空字符串 "" 清除并关闭
                        自动开始；未配置时设备不发自动开始请求。
  --port PORT           手动指定串口；默认自动发现 Espressif 设备

login 选项：
  --provider NAME       claude（默认）/ chatgpt（别名 codex）/
                        antigravity（别名 gemini、agy）
  --port PORT          手动指定串口；默认自动发现 Espressif 设备
  --no-browser          不自动打开浏览器

list / fetchNow / erase 也接受可选的 --port PORT。
`;

export function parseUtcOffset(value: string): number {
  const match = /^([+-]?)(\d{1,2}):(\d{2})$/.exec(value);
  if (!match) throw new CliError("时区格式应为 +08:00 或 -05:30");
  const sign = match[1] === "-" ? -1 : 1;
  const hours = Number(match[2]);
  const minutes = Number(match[3]);
  const result = sign * (hours * 60 + minutes);
  if (hours > 14 || minutes > 59 || result < -14 * 60 || result > 14 * 60) {
    throw new CliError("时区偏移超出有效范围");
  }
  return result;
}

function requireString(value: string | undefined, option: string): string {
  if (!value?.trim()) throw new CliError(`缺少必要参数 ${option}`);
  return value;
}

export const MAX_API_KEYS = 4;
const MAX_API_KEY_LENGTH = 128;

export const MAX_ROWS = 4;
export const MERGED_BALANCE_ROW = "deepseek+openrouter";
const ROW_SOURCES = ["chatgpt", "claude", "antigravity", "deepseek", "openrouter"];
// 别名只用于输入，回显统一使用规范名。
const SOURCE_ALIASES = new Map<string, string>([
  ["gemini", "antigravity"],
  ["agy", "antigravity"],
]);
// 窗口来源及各自支持的窗口：antigravity 区分 Gemini（7d）与 Claude/GPT
// （3p-7d / 3p-5h）两个额度池，没有 Gemini 5h。
const ROW_WINDOWS = new Map<string, readonly string[]>([
  ["chatgpt", ["7d", "5h"]],
  ["claude", ["7d", "5h"]],
  ["antigravity", ["7d", "3p-7d", "3p-5h"]],
]);
const MIN_REFRESH_SECONDS = 10;
const MAX_REFRESH_SECONDS = 24 * 60 * 60;

// 每行刷新间隔：整数 + s/m/h，例如 30s、10m、1h；范围 10 秒～24 小时。
export function parseRefreshInterval(value: string): number {
  const match = /^(\d+)([smh])$/.exec(value);
  if (!match) throw new CliError(`刷新间隔格式应为 30s / 10m / 1h：${value}`);
  const scale = match[2] === "s" ? 1 : match[2] === "m" ? 60 : 3600;
  const seconds = Number(match[1]) * scale;
  if (seconds < MIN_REFRESH_SECONDS || seconds > MAX_REFRESH_SECONDS) {
    throw new CliError(`刷新间隔需在 10 秒到 24 小时之间：${value}`);
  }
  return seconds;
}

// 与固件 row_config.h 同一套语法：逗号分隔、顺序即行序，窗口行可带窗口；余额行
// 可写合并行 deepseek+openrouter；gemini/agy 是 antigravity 的别名，回显用规范名。
// 在电脑侧先校验，避免把明显写错的配置下发到设备。
export function parseRows(value: string): string {
  const tokens = value.split(",").map((token) => token.trim());
  if (tokens.some((token) => token.length === 0)) {
    throw new CliError("--rows 不能有空项，例如 chatgpt:7d,deepseek,openrouter");
  }
  if (tokens.length > MAX_ROWS) throw new CliError(`--rows 最多 ${MAX_ROWS} 行`);
  const normalized = tokens.map((token) => {
    const atIndex = token.indexOf("@");
    const base = atIndex < 0 ? token : token.slice(0, atIndex);
    const interval = atIndex < 0 ? undefined : token.slice(atIndex + 1);
    if (interval !== undefined) parseRefreshInterval(interval);
    const parts = base.split(":");
    if (parts.length > 2) throw new CliError(`--rows 项格式错误：${token}`);
    const [rawName, window] = parts;
    const name = SOURCE_ALIASES.get(rawName) ?? rawName;
    const isMergedBalance = name === MERGED_BALANCE_ROW;
    if (!isMergedBalance && !ROW_SOURCES.includes(name)) {
      throw new CliError(`--rows 里有未知来源：${rawName}`);
    }
    if (window !== undefined) {
      if (isMergedBalance) throw new CliError(`${name} 不接受窗口后缀`);
      const allowedWindows = ROW_WINDOWS.get(name);
      if (!allowedWindows) throw new CliError(`${name} 不接受窗口后缀`);
      if (!allowedWindows.includes(window)) {
        if (name === "antigravity" && window === "5h") {
          throw new CliError(
            "antigravity 不支持 5h（没有 Gemini 5 小时额度）；只支持 7d、3p-7d 或 3p-5h",
          );
        }
        throw new CliError(
          name === "antigravity"
            ? `antigravity 的窗口只接受 7d、3p-7d 或 3p-5h：${window}`
            : `窗口只接受 7d 或 5h：${window}`,
        );
      }
    }
    const description = window === undefined ? name : `${name}:${window}`;
    return interval === undefined ? description : `${description}@${interval}`;
  });
  return normalized.join(",");
}

function isCanonicalIpv4(host: string): boolean {
  const parts = host.split(".");
  if (parts.length !== 4) return false;
  return parts.every(
    (part) => /^(?:0|[1-9][0-9]{0,2})$/.test(part) && Number(part) <= 255,
  );
}

// 与固件一致：标准 URL 规范化后的主机若以数字结尾，就必须是标准四段十进制 IPv4。
function isNonCanonicalNumericHost(host: string): boolean {
  const lastLabel = host.replace(/\.+$/, "").split(".").at(-1) ?? "";
  return /^(?:[0-9]+|0x[0-9a-f]*)$/i.test(lastLabel) && !isCanonicalIpv4(host);
}

// --cli-server 只接受 http://host[:port]（省略端口默认 8787，可带一个末尾 /）；
// 空字符串表示清除。与解析串口前一致，电脑侧先拦掉无法下发或不合理的地址。
export function parseCliServerUrl(value: string): string {
  if (value === "") return "";
  // 报错不回显原始地址：用户可能误把带密码的 URL 传进来。
  const invalidMessage =
    "--cli-server 应为 http://host[:port] 形式，端口范围为 1～65535（省略时默认 8787），不能带路径、查询、fragment 或用户信息（末尾 / 会规范化去掉）";
  const match = /^http:\/\/([^/?#@\\\s]+)(\/)?$/i.exec(value);
  if (!match) {
    throw new CliError(invalidMessage);
  }
  const authority = match[1];
  const colon = authority.lastIndexOf(":");
  // 一个主机最多一个冒号（端口）；IPv6 字面量和空端口都拒绝。
  if (colon >= 0 && authority.indexOf(":") !== colon) {
    throw new CliError(invalidMessage);
  }
  const portText = colon >= 0 ? authority.slice(colon + 1) : "";
  if (colon >= 0 && !/^[0-9]{1,5}$/.test(portText)) {
    throw new CliError(invalidMessage);
  }
  const port = colon < 0 ? 8787 : Number(portText);
  if (port < 1 || port > 65535) {
    throw new CliError("--cli-server 的端口需在 1～65535 之间");
  }
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    throw new CliError(invalidMessage);
  }
  if (
    url.protocol !== "http:" ||
    url.username !== "" ||
    url.password !== "" ||
    url.pathname !== "/" ||
    url.search !== "" ||
    url.hash !== "" ||
    // 设备侧只解析 IPv4/主机名，不接受 IPv6 字面量；主机名长度上限与固件一致。
    url.hostname.includes(":") ||
    url.hostname.startsWith("[") ||
    url.hostname.length > 63 ||
    // 与固件共同的主机字符集；IDN 已被 Node URL 转成 punycode。
    !/^[A-Za-z0-9._-]+$/.test(url.hostname) ||
    // Node 可能保留 `127.0.0.1..` 这类非规范数字主机；它必须与固件一样被拒绝，
    // 而 `0x` 这类标准 URL 会规范化的输入则按规范化后的主机判断。
    isNonCanonicalNumericHost(url.hostname)
  ) {
    throw new CliError(invalidMessage);
  }
  return `http://${url.hostname}:${port}`;
}

// 同一平台最多 4 个 key：可重复传入，也可用逗号或换行分隔；重复 key 去重。
export function parseApiKeys(values: string[] | undefined, option: string): string[] {
  if (values === undefined) return [];
  const keys = values
    .flatMap((value) => value.split(/[\n\r,]+/))
    .map((value) => value.trim())
    .filter((value) => value.length > 0);
  const unique = [...new Set(keys)];
  if (unique.length === 0) throw new CliError(`${option} 不能为空`);
  if (unique.length > MAX_API_KEYS) {
    throw new CliError(`${option} 最多支持 ${MAX_API_KEYS} 个 key`);
  }
  if (unique.some((key) => key.length > MAX_API_KEY_LENGTH)) {
    throw new CliError(`${option} 的单个 key 不能超过 ${MAX_API_KEY_LENGTH} 个字符`);
  }
  return unique;
}

function redactSensitiveText(text: string): string {
  return text
    .replace(
      /((?:access_token|refresh_token|id_token|wifi_password|code_verifier|code)=)[^\s&"']+/gi,
      "$1[已隐藏]",
    )
    .replace(/sk-ant-[A-Za-z0-9_-]+/g, "[Claude 凭据已隐藏]")
    .replace(/eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+/g, "[JWT 已隐藏]");
}

// 合并余额行不支持单平台多账号。CLI 只知道本次传入的 key，设备已有 key 的情况
// 由设备侧对最终配置做权威校验；这里只在能确定冲突时提前拒绝。
function assertMergedBalanceKeys(
  rows: string,
  deepseekKeys: string[],
  openrouterKeys: string[],
): void {
  const hasMergedRow = rows
    .split(",")
    .some((row) => row.split("@")[0] === MERGED_BALANCE_ROW);
  if (!hasMergedRow) return;
  const conflicts: string[] = [];
  if (deepseekKeys.length > 1) {
    conflicts.push(`DeepSeek 提供了 ${deepseekKeys.length} 个 key`);
  }
  if (openrouterKeys.length > 1) {
    conflicts.push(`OpenRouter 提供了 ${openrouterKeys.length} 个 key`);
  }
  if (conflicts.length > 0) {
    throw new CliError(
      `合并行 ${MERGED_BALANCE_ROW} 要求每个平台最多 1 个 key；本次 ${conflicts.join("、")}`,
    );
  }
}

export type LoginProvider = "claude" | "chatgpt" | "antigravity";
const LOGIN_PROVIDERS = new Map<string, LoginProvider>([
  ["claude", "claude"],
  ["chatgpt", "chatgpt"],
  ["codex", "chatgpt"],
  ["antigravity", "antigravity"],
  ["gemini", "antigravity"],
  ["agy", "antigravity"],
]);

export function parseLoginProvider(value: string): LoginProvider {
  const provider = LOGIN_PROVIDERS.get(value);
  if (!provider) {
    throw new CliError(
      "--provider 只接受 claude、chatgpt（别名 codex）、antigravity（别名 gemini、agy）",
    );
  }
  return provider;
}

function printError(error: unknown): void {
  const primary = error instanceof Error ? error.message : String(error);
  console.error(`错误：${redactSensitiveText(primary)}`);

  const seen = new Set<unknown>();
  let current: unknown = error;
  const details: string[] = [];
  while (current instanceof Error && !seen.has(current)) {
    seen.add(current);
    if (current.stack) details.push(redactSensitiveText(current.stack));
    current = current.cause;
  }
  if (details.length > 0) console.error(`详细错误：\n${details.join("\n由以下原因引起：\n")}`);
}

async function updateDevice(args: string[]): Promise<void> {
  const { values } = parseArgs({
    args,
    strict: true,
    allowPositionals: false,
    options: {
      port: { type: "string" },
      ssid: { type: "string" },
      password: { type: "string" },
      "deepseek-key": { type: "string", multiple: true },
      "openrouter-key": { type: "string", multiple: true },
      "utc-offset": { type: "string" },
      rows: { type: "string" },
      "cli-server": { type: "string" },
    },
  });
  const payload: Record<string, unknown> = { cmd: "configure" };

  // 两个平台可以独立更新；同一平台的多个 key 以换行分隔下放设备。
  const deepseekKeys = parseApiKeys(values["deepseek-key"], "--deepseek-key");
  const openrouterKeys = parseApiKeys(values["openrouter-key"], "--openrouter-key");
  if (deepseekKeys.length > 0) payload.deepseek_key = deepseekKeys.join("\n");
  if (openrouterKeys.length > 0) payload.openrouter_key = openrouterKeys.join("\n");

  // 纯参数校验全部放在解析串口之前：写错 rows/时区/密钥/CLI 服务器时应先看到
  // 参数错误，而不是「未发现串口」。
  if (values["utc-offset"] !== undefined) {
    payload.utc_offset_minutes = parseUtcOffset(values["utc-offset"]);
  }

  if (values.rows !== undefined) {
    const rows = parseRows(values.rows);
    assertMergedBalanceKeys(rows, deepseekKeys, openrouterKeys);
    payload.rows = rows;
  }

  if (values["cli-server"] !== undefined) {
    payload.cli_server = parseCliServerUrl(values["cli-server"]);
  }

  // Wi-Fi：给了 --ssid 或 --password 才更新；改 SSID 而未给密码时交互补齐。
  if (values.ssid !== undefined || values.password !== undefined) {
    if (values.ssid !== undefined) {
      payload.wifi_ssid = requireString(values.ssid, "--ssid");
    }
    payload.wifi_password =
      values.password !== undefined
        ? values.password
        : await readHidden("Wi-Fi 密码：", "--password");
  }

  const updatedFields = Object.keys(payload).filter((key) => key !== "cmd");
  if (updatedFields.length === 0) {
    throw new CliError(
      "请至少指定一个要更新的参数：--ssid / --password / --deepseek-key / --openrouter-key / --utc-offset / --rows / --cli-server",
    );
  }

  const port = await resolvePort(values.port);

  console.log("正在写入设备配置（不会触发 OAuth）……");
  await requestDevice(port, payload);
  console.log(`更新完成（${updatedFields.join("、")}）`);
}

async function loginDevice(args: string[]): Promise<void> {
  const { values } = parseArgs({
    args,
    strict: true,
    allowPositionals: false,
    options: {
      port: { type: "string" },
      "no-browser": { type: "boolean", default: false },
      provider: { type: "string", default: "claude" },
    },
  });
  const provider = parseLoginProvider(values.provider);
  const isClaude = provider === "claude";
  const isAntigravity = provider === "antigravity";
  const port = await resolvePort(values.port);
  // 没权限时先报，别让用户走完浏览器授权才发现写不进设备。
  await assertPortAccessible(port);
  if (isClaude) {
    const status = await requestDevice(port, { cmd: "status" });
    if (status.usage_provider !== "claude" && status.claude_supported !== true) {
      throw new DeviceError("请先烧录支持 Claude 的固件，再运行 login");
    }
  }
  if (isAntigravity) {
    const status = await requestDevice(port, { cmd: "status" });
    if (!("antigravity_configured" in status)) {
      throw new DeviceError("请先烧录支持 Antigravity 的固件，再运行 login");
    }
  }
  // Antigravity 的 Google 客户端来自本地配置/环境变量：缺了就在打开浏览器前报错。
  const googleClient = isAntigravity ? loadGoogleClient() : undefined;
  const login = isClaude
    ? (onUrl: (url: string) => void | Promise<void>) => claudeBrowserLogin(onUrl)
    : isAntigravity
      ? (onUrl: (url: string) => void | Promise<void>) =>
          googleBrowserLogin(onUrl, googleClient!)
      : (onUrl: (url: string) => void | Promise<void>) => browserLogin(onUrl);
  const tokens = await login(async (url) => {
    console.log(`正在打开 OAuth 授权页：${url}`);
    if (!values["no-browser"]) {
      try {
        await open(url);
      } catch (error) {
        const detail = error instanceof Error ? error.message : String(error);
        console.error(`无法自动打开浏览器：${detail}`);
      }
    }
    console.log("等待浏览器登录完成并回调 CLI……");
  });
  const loginPayload = {
    cmd: isClaude ? "claude_login" : isAntigravity ? "antigravity_login" : "login",
    access_token: tokens.accessToken,
    refresh_token: tokens.refreshToken,
    // antigravity 用邮箱做展示，claude 不需要账号字段。
    ...(isClaude
      ? {}
      : isAntigravity
        ? tokens.accountId
          ? { account: tokens.accountId }
          : {}
        : { account_id: tokens.accountId }),
    expires_at: tokens.expiresAt,
  };
  const redactedAuthenticationBody = Object.fromEntries(
    tokens.diagnostics.fields.map(({ name, displayValue }) => [name, displayValue]),
  );
  const serialRequestBytes = Buffer.byteLength(
    `${JSON.stringify({ request_id: "000000000000", ...loginPayload })}\n`,
    "utf8",
  );
  console.log(
    `OAuth 鉴权响应体（敏感字段已隐藏；${tokens.diagnostics.bodyByteSource} ` +
      `${tokens.diagnostics.bodyBytes} B）：`,
  );
  console.log(JSON.stringify(redactedAuthenticationBody, null, 2));
  console.log(
    "字段大小（JSON 序列化后）：" +
      tokens.diagnostics.fields
        .map(({ name, serializedBytes }) => `${name}=${serializedBytes} B`)
        .join("；"),
  );
  console.log(`将下放的串口 login JSON：${serialRequestBytes} B（含 request_id 和换行符）`);
  console.log(
    "OAuth 登录成功，正在下放凭据（token 不会写入电脑文件）……",
  );
  const response = await requestDevice(port, loginPayload);
  const providerName = isClaude ? "Claude" : isAntigravity ? "Antigravity" : "ChatGPT";
  const accountLabel = String(response.account_id ?? tokens.accountId ?? "已更新");
  console.log(`${providerName} 登录凭据已写入设备：${accountLabel}`);
}

async function simpleCommand(command: Exclude<Command, "update" | "login">, args: string[]) {
  const { values } = parseArgs({
    args,
    strict: true,
    allowPositionals: false,
    options: { port: { type: "string" } },
  });
  const port = await resolvePort(values.port);
  // CLI 名称可以保持面向用户的语义，串口协议则继续使用固件已有的命令名。
  const protocolCommand =
    command === "list" ? "status" : command === "fetchNow" ? "refresh" : command;
  const response = await requestDevice(port, { cmd: protocolCommand });
  const { request_id: _requestId, ok: _ok, ...safe } = response;
  console.log(JSON.stringify(safe, null, 2));
}

export async function run(argv = process.argv.slice(2)): Promise<void> {
  const [rawCommand, ...args] = argv;
  if (!rawCommand || rawCommand === "--help" || rawCommand === "-h") {
    console.log(HELP);
    return;
  }
  if (!["update", "login", "list", "fetchNow", "erase"].includes(rawCommand)) {
    throw new CliError(`未知命令：${rawCommand}\n\n${HELP}`);
  }
  const command = rawCommand as Command;
  if (command === "update") await updateDevice(args);
  else if (command === "login") await loginDevice(args);
  else await simpleCommand(command, args);
}

if (import.meta.url === `file://${process.argv[1]}`) {
  run().catch((error: unknown) => {
    if (error instanceof AbortError) {
      console.error("\n已取消。");
      process.exitCode = 130;
      return;
    }
    if (
      error instanceof OAuthError ||
      error instanceof DeviceError ||
      error instanceof CliError
    ) {
      printError(error);
      process.exitCode = 1;
      return;
    }
    printError(error);
    process.exitCode = 1;
  });
}
