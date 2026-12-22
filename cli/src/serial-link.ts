import { randomUUID } from "node:crypto";
import { constants } from "node:fs";
import { access } from "node:fs/promises";

import { Presets, SingleBar } from "cli-progress";
import { SerialPort } from "serialport";

import { DeviceError } from "./errors.js";
import type { JsonObject } from "./oauth.js";

const BAUD_RATE = 115_200;
const RETRY_BASE_DELAY_MS = 1_000;
const RETRY_MAX_DELAY_MS = 5_000;
// 每个串口请求的等待上限。设备普通 HTTP 抓取期间串口命令可能被推迟；CLI 给足
// 300 秒，避免把仍在等待设备响应误报为发送失败。
export const DEVICE_COMMAND_TIMEOUT_MS = 300_000;
// ESP32-C3 USB CDC 的 Arduino 接收缓冲很小。大行一次写入会在 loop() 消费前溢出，
// 造成 JSON 被截断；分段并留出消费时间。
const WRITE_CHUNK_BYTES = 64;
const WRITE_CHUNK_DELAY_MS = 4;

type ListedPort = Awaited<ReturnType<typeof SerialPort.list>>[number];

function delay(milliseconds: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, milliseconds));
}

function isEspressifPort(port: ListedPort): boolean {
  if (port.vendorId?.toLowerCase() === "303a") return true;
  const description = [
    port.manufacturer,
    port.pnpId,
    port.serialNumber,
    port.productId,
  ]
    .filter(Boolean)
    .join(" ")
    .toLowerCase();
  return /espressif|usb jtag|esp32/.test(description);
}

function describePort(port: ListedPort): string {
  const label = [port.manufacturer, port.pnpId].filter(Boolean).join(" ");
  return label ? `${port.path}（${label}）` : port.path;
}

export function selectAutoPort(ports: ListedPort[]): string {
  const espressifPorts = ports.filter(isEspressifPort);
  const candidates = espressifPorts.length > 0 ? espressifPorts : ports.length === 1 ? ports : [];
  if (candidates.length === 1) return candidates[0].path;

  const found = ports.length > 0 ? `检测到：${ports.map(describePort).join("；")}` : "未检测到串口";
  if (candidates.length > 1) {
    throw new DeviceError(`发现多个 Espressif 串口，请用 --port 指定。${found}`);
  }
  throw new DeviceError(`未自动发现 Espressif 串口；请连接设备，或用 --port 指定。${found}`);
}

export async function resolvePort(explicitPort?: string): Promise<string> {
  if (explicitPort?.trim()) return explicitPort;
  try {
    return selectAutoPort(await SerialPort.list());
  } catch (error) {
    if (error instanceof DeviceError) throw error;
    const detail = error instanceof Error ? error.message : String(error);
    throw new DeviceError(`枚举串口失败：${detail}`, { cause: error });
  }
}

function isPortMissingError(error: unknown): boolean {
  if (!(error instanceof Error)) return false;
  const code = (error as NodeJS.ErrnoException).code;
  return code === "ENOENT" || /no such file or directory|ENOENT/i.test(error.message);
}

function isPortPermissionError(error: unknown): boolean {
  if (!(error instanceof Error)) return false;
  const code = (error as NodeJS.ErrnoException).code;
  return (
    code === "EACCES" ||
    code === "EPERM" ||
    /permission denied|access is denied|EACCES|EPERM/i.test(error.message)
  );
}

const PORT_PERMISSION_HINT =
  "设备节点通常属于 root:dialout（0660），当前用户不在 dialout 组。" +
  "解决：sudo usermod -aG dialout $USER 后重新登录，或用 udev 规则把 Espressif 设备放进 plugdev 组。" +
  "注意 sudo 会清空 HTTPS_PROXY，代理环境下会让 OAuth 交换以 403 失败。";

export function describePortOpenError(path: string, error: unknown): Error {
  if (isPortPermissionError(error)) {
    return new DeviceError(
      `无法打开串口 ${path}：权限不足（EACCES/EPERM）。${PORT_PERMISSION_HINT}`,
      { cause: error },
    );
  }
  if (isPortMissingError(error)) {
    return new DeviceError(
      `找不到串口 ${path}：设备可能没插好，或需要用 --port 指定其他路径`,
      { cause: error },
    );
  }
  return error instanceof Error ? error : new Error(String(error));
}

/** 在打开浏览器、走完 OAuth 之前先确认串口能读写，避免白跑一趟授权。 */
export async function assertPortAccessible(path: string): Promise<void> {
  try {
    await access(path, constants.R_OK | constants.W_OK);
  } catch (error) {
    throw describePortOpenError(path, error);
  }
}

function openPort(port: SerialPort): Promise<void> {
  return new Promise((resolve, reject) => {
    port.open((error) => (error ? reject(describePortOpenError(port.path, error)) : resolve()));
  });
}

export function isUnsupportedControlLineError(error: unknown): boolean {
  if (!(error instanceof Error)) return false;
  return /operation not supported|not supported, cannot set|ENOTSUP/i.test(error.message);
}

function setIdleControlLines(port: SerialPort): Promise<void> {
  return new Promise((resolve, reject) => {
    port.set({ dtr: false, rts: false }, (error) => {
      if (!error || isUnsupportedControlLineError(error)) resolve();
      else reject(error);
    });
  });
}

function flushInput(port: SerialPort): Promise<void> {
  return new Promise((resolve, reject) => {
    port.flush((error) => (error ? reject(error) : resolve()));
  });
}

function write(port: SerialPort, data: Buffer, isCancelled: () => boolean): Promise<void> {
  return new Promise((resolve, reject) => {
    port.write(data, (writeError) => {
      if (writeError) return reject(writeError);
      // 请求可能已经完成并关闭了端口；不要再对一个已关闭的端口等待 drain。
      if (isCancelled()) return resolve();
      port.drain((drainError) => (drainError ? reject(drainError) : resolve()));
    });
  });
}

export async function writeFramed(
  port: SerialPort,
  data: Buffer,
  onProgress?: (bytesSent: number) => void,
  isCancelled: () => boolean = () => false,
): Promise<void> {
  let bytesSent = 0;
  for (let offset = 0; offset < data.length; offset += WRITE_CHUNK_BYTES) {
    // 响应可能在分块之间到达；settled 后不要再写剩余块，也不要在关闭后更新进度。
    if (isCancelled()) return;
    const chunk = data.subarray(offset, offset + WRITE_CHUNK_BYTES);
    await write(port, chunk, isCancelled);
    if (isCancelled()) return;
    bytesSent += chunk.length;
    onProgress?.(bytesSent);
    if (offset + WRITE_CHUNK_BYTES < data.length) await delay(WRITE_CHUNK_DELAY_MS);
  }
}

/**
 * 等待设备响应期间的进度提示。从第 2 次发送起只说明还在等设备回复，不声称写入失败：
 * 设备可能正在刷新网络数据，串口命令被推迟了。
 */
export function sendAttemptNote(sendCount: number): string {
  if (sendCount <= 1) return "";
  return `设备尚未响应，第 ${sendCount} 次发送（可能在刷新网络数据）`;
}

/** 第 1 次发送后等 1 秒，之后 2、4 秒，再按 5 秒上限重发，避免积压大量串口副本。 */
export function sendRetryDelayMs(sendCount: number): number {
  const exponent = Math.max(0, sendCount - 1);
  return Math.min(RETRY_MAX_DELAY_MS, RETRY_BASE_DELAY_MS * 2 ** exponent);
}

export function requestTimeoutMessage(
  command: unknown,
  requestId: string,
  payloadBytes: number,
  sendCount: number,
): string {
  return (
    "等待设备响应超时；请确认设备已正常启动而不是停在 Boot 模式" +
    "，或设备正在进行网络刷新（串口命令会被推迟）" +
    `（命令：${String(command ?? "未知")}；请求 ID：${requestId}；` +
    `有效载荷：${payloadBytes} B；已发送：${sendCount} 次）`
  );
}

function createSendProgress(totalBytes: number): SingleBar | undefined {
  if (totalBytes <= WRITE_CHUNK_BYTES || !process.stderr.isTTY) return undefined;
  const bar = new SingleBar(
    {
      // USB 复位/设备忙的时候整包会重发：从第 2 次起说明设备尚未响应，别让人以为卡死。
      format: "发送 [{bar}] {percentage}% | {value}/{total} B{retry}",
      clearOnComplete: true,
      hideCursor: true,
    },
    Presets.shades_classic,
  );
  bar.start(totalBytes, 0, { retry: "" });
  return bar;
}

function closePort(port: SerialPort): Promise<void> {
  if (!port.isOpen) return Promise.resolve();
  return new Promise((resolve) => port.close(() => resolve()));
}

export async function requestDevice(
  path: string,
  payload: JsonObject,
  timeoutMs = DEVICE_COMMAND_TIMEOUT_MS,
): Promise<JsonObject> {
  const port = new SerialPort({ path, baudRate: BAUD_RATE, autoOpen: false });
  return requestDeviceOnPort(port, payload, timeoutMs);
}

/** 供测试注入端口；生产路径只通过 requestDevice() 构造真实 SerialPort。 */
export async function requestDeviceOnPort(
  port: SerialPort,
  payload: JsonObject,
  timeoutMs = DEVICE_COMMAND_TIMEOUT_MS,
): Promise<JsonObject> {
  const path = port.path;
  const requestId = randomUUID().replaceAll("-", "").slice(0, 12);
  const encoded = Buffer.from(
    `${JSON.stringify({ request_id: requestId, ...payload })}\n`,
    "utf8",
  );

  try {
    await openPort(port);
    // Native USB DTR/RTS also control reset and the ROM boot strap. Release both
    // immediately, then tolerate any reset by retrying the same request ID.
    await setIdleControlLines(port);
    await delay(250);
    await flushInput(port);

    return await new Promise<JsonObject>((resolve, reject) => {
      let receiveBuffer = "";
      let sending = false;
      let settled = false;
      let sendCount = 0;
      let retryTimer: NodeJS.Timeout | undefined;
      let timeoutTimer: NodeJS.Timeout | undefined;
      const progress = createSendProgress(encoded.length);

      const finish = (error?: Error, response?: JsonObject) => {
        if (settled) return;
        settled = true;
        if (retryTimer) clearTimeout(retryTimer);
        if (timeoutTimer) clearTimeout(timeoutTimer);
        progress?.stop();
        port.off("data", onData);
        port.off("close", onClose);
        // 保留 onError：关闭串口可能取消已经交给驱动的写入，迟到的 error 事件
        // 如果没有监听器，EventEmitter 会抛未捕获异常。
        if (error) reject(error);
        else resolve(response ?? {});
      };

      const scheduleNextSend = () => {
        if (settled) return;
        if (retryTimer) clearTimeout(retryTimer);
        retryTimer = setTimeout(() => {
          retryTimer = undefined;
          void send();
        }, sendRetryDelayMs(sendCount));
      };

      const send = async () => {
        if (sending || settled) return;
        sending = true;
        try {
          sendCount += 1;
          const note = sendAttemptNote(sendCount);
          const retry = note ? ` | ${note}` : "";
          progress?.update(0, { retry });
          await writeFramed(
            port,
            encoded,
            (bytesSent) => progress?.update(bytesSent, { retry }),
            () => settled,
          );
        } catch (error) {
          const detail = error instanceof Error ? error.message : String(error);
          finish(new DeviceError(`无法访问串口 ${path}：${detail}`, { cause: error }));
        } finally {
          sending = false;
          scheduleNextSend();
        }
      };

      const onData = (chunk: Buffer) => {
        receiveBuffer += chunk.toString("utf8");
        for (;;) {
          const newline = receiveBuffer.indexOf("\n");
          if (newline < 0) break;
          const line = receiveBuffer.slice(0, newline).trim();
          receiveBuffer = receiveBuffer.slice(newline + 1);
          if (!line) continue;
          let response: unknown;
          try {
            response = JSON.parse(line);
          } catch {
            continue;
          }
          if (
            response !== null &&
            typeof response === "object" &&
            !Array.isArray(response) &&
            (response as JsonObject).request_id === requestId
          ) {
            const object = response as JsonObject;
            if (object.ok !== true) {
              const errorMessage = String(object.error ?? "设备拒绝了请求");
              finish(
                new DeviceError(
                  errorMessage === "未知命令"
                    ? "设备固件不支持该命令，请先烧录最新固件"
                    : errorMessage,
                ),
              );
            } else {
              finish(undefined, object);
            }
          }
        }
      };

      const onError = (error: Error) => {
        if (settled) return;
        finish(new DeviceError(`无法访问串口 ${path}：${error.message}`, { cause: error }));
      };
      const onClose = (error?: Error | null) => {
        if (settled) return;
        finish(
          error
            ? new DeviceError(`串口 ${path} 已断开，请重新连接设备后再试`, { cause: error })
            : new DeviceError(`串口 ${path} 已断开，请重新连接设备后再试`),
        );
      };
      port.on("data", onData);
      port.on("error", onError);
      port.once("close", onClose);

      timeoutTimer = setTimeout(
        () =>
          finish(
            new DeviceError(
              requestTimeoutMessage(payload.cmd, requestId, encoded.length, sendCount),
            ),
          ),
        timeoutMs,
      );
      void send();
    });
  } catch (error) {
    if (error instanceof DeviceError) throw error;
    const detail = error instanceof Error ? error.message : String(error);
    throw new DeviceError(`无法访问串口 ${path}：${detail}`, { cause: error });
  } finally {
    await closePort(port);
  }
}
