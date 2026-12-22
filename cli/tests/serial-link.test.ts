import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import test from "node:test";

import type { SerialPort } from "serialport";

import { DeviceError } from "../src/errors.js";
import {
  DEVICE_COMMAND_TIMEOUT_MS,
  describePortOpenError,
  isUnsupportedControlLineError,
  requestDeviceOnPort,
  requestTimeoutMessage,
  selectAutoPort,
  sendAttemptNote,
  sendRetryDelayMs,
  writeFramed,
} from "../src/serial-link.js";

test("ignores only unsupported USB control-line operations", () => {
  assert.equal(
    isUnsupportedControlLineError(new Error("Operation not supported, cannot set")),
    true,
  );
  assert.equal(isUnsupportedControlLineError(new Error("ENOTSUP")), true);
  assert.equal(isUnsupportedControlLineError(new Error("Permission denied")), false);
  assert.equal(isUnsupportedControlLineError("not supported"), false);
});

test("auto-selects the Espressif serial device", () => {
  const ports = [
    { path: "/dev/ttyUSB0", vendorId: "1a86", manufacturer: "QinHeng" },
    { path: "/dev/ttyACM0", vendorId: "303A", manufacturer: "Espressif" },
  ] as Parameters<typeof selectAutoPort>[0];
  assert.equal(selectAutoPort(ports), "/dev/ttyACM0");
});

test("requires --port when automatic discovery is ambiguous", () => {
  const ports = [
    { path: "/dev/ttyACM0", vendorId: "303a", manufacturer: "Espressif" },
    { path: "/dev/ttyACM1", vendorId: "303a", manufacturer: "Espressif" },
  ] as Parameters<typeof selectAutoPort>[0];
  assert.throws(() => selectAutoPort(ports), DeviceError);
});

test("notes waiting for the device without claiming the write failed", () => {
  assert.equal(sendAttemptNote(1), "");
  const second = sendAttemptNote(2);
  assert.match(second, /第 2 次发送/);
  assert.match(second, /尚未响应/);
  assert.doesNotMatch(second, /发送失败/);
  assert.match(sendAttemptNote(3), /第 3 次发送/);
});

test("backs off retries quickly at first, then caps the delay", () => {
  assert.deepEqual(
    [1, 2, 3, 4, 5, 6, 10].map(sendRetryDelayMs),
    [1_000, 2_000, 4_000, 5_000, 5_000, 5_000, 5_000],
  );
});

test("waits at least five minutes per serial request for device network refreshes", () => {
  // 设备抓取期间串口命令会被推迟；旧的 20 秒窗口在真机上会误报，不能再退回去。
  assert.ok(DEVICE_COMMAND_TIMEOUT_MS >= 5 * 60 * 1000);
});

test("timeout message keeps the command, request id and send count", () => {
  const message = requestTimeoutMessage("login", "abc123", 640, 7);
  assert.match(message, /命令：login/);
  assert.match(message, /请求 ID：abc123/);
  assert.match(message, /有效载荷：640 B/);
  assert.match(message, /已发送：7 次/);
  assert.doesNotMatch(message, /自动开始/);
});

test("stops sending chunks after the response has already settled", async () => {
  let writes = 0;
  let progress = 0;
  let cancelled = false;
  const fakePort = {
    write: (_data: Buffer, callback: (error?: Error | null) => void) => {
      writes += 1;
      callback(null);
      return true;
    },
    drain: (callback: (error?: Error | null) => void) => {
      callback(null);
      return true;
    },
  } as unknown as SerialPort;

  await writeFramed(
    fakePort,
    Buffer.alloc(200),
    (sent) => {
      progress = sent;
      cancelled = true;
    },
    () => cancelled,
  );

  assert.equal(writes, 1);
  assert.equal(progress, 64);

  writes = 0;
  await writeFramed(fakePort, Buffer.alloc(200), undefined, () => true);
  assert.equal(writes, 0);
});

test("explains how to fix serial permission errors", () => {
  const error = Object.assign(new Error("Error: Permission denied, cannot open /dev/ttyACM0"), {
    code: "EACCES",
  });
  const mapped = describePortOpenError("/dev/ttyACM0", error);
  assert.ok(mapped instanceof DeviceError);
  assert.match(mapped.message, /dialout/);
  assert.match(mapped.message, /usermod -aG dialout/);
  assert.match(mapped.message, /HTTPS_PROXY/);
  assert.equal((mapped as { cause?: unknown }).cause, error);
});

test("passes non-permission port errors through unchanged", () => {
  const error = new Error("Port is not open");
  assert.equal(describePortOpenError("/dev/ttyACM0", error), error);
  assert.equal(describePortOpenError("/dev/ttyACM0", "boom").message, "boom");
});

test("maps missing ports to a clear error", () => {
  const error = Object.assign(new Error("Error: No such file or directory, cannot open /dev/ttyACM9"), {
    code: "ENOENT",
  });
  const mapped = describePortOpenError("/dev/ttyACM9", error);
  assert.ok(mapped instanceof DeviceError);
  assert.match(mapped.message, /\/dev\/ttyACM9/);
  assert.match(mapped.message, /--port/);
});

class FakePort extends EventEmitter {
  path = "/dev/fake";
  isOpen = false;
  writes: Buffer[] = [];
  drains = 0;
  onWrite?: (data: Buffer) => void;

  open(callback: (error?: Error | null) => void) {
    this.isOpen = true;
    callback();
  }

  set(_options: { dtr?: boolean; rts?: boolean }, callback: (error?: Error | null) => void) {
    callback();
  }

  flush(callback: (error?: Error | null) => void) {
    callback();
  }

  write(data: Buffer, callback: (error?: Error | null) => void) {
    this.writes.push(Buffer.from(data));
    callback();
    this.onWrite?.(data);
    return true;
  }

  drain(callback: (error?: Error | null) => void) {
    this.drains += 1;
    callback();
    return true;
  }

  close(callback: (error?: Error | null) => void) {
    this.isOpen = false;
    callback();
  }
}

test("a valid response stops a large request mid-frame and consumes late close errors", async () => {
  const port = new FakePort();
  port.onWrite = (data) => {
    const match = /"request_id":"([^"]+)"/.exec(data.toString("utf8"));
    if (!match) return;
    port.emit(
      "data",
      Buffer.from(JSON.stringify({ request_id: match[1], ok: true, value: 42 }) + "\n"),
    );
  };
  // 关闭时驱动可能取消在途写入并迟到地发出 error 事件；不能再是未捕获异常。
  port.close = (callback) => {
    port.isOpen = false;
    port.emit("error", new Error("late write failure"));
    callback();
  };

  const response = await requestDeviceOnPort(
    port as unknown as SerialPort,
    { cmd: "login", pad: "x".repeat(500) },
    1_000,
  );
  assert.equal(response.value, 42);
  assert.equal(port.writes.length, 1);
});

test("a response during an in-flight chunk skips drain and keeps only the error listener", async () => {
  const port = new FakePort();
  let requestId = "";
  let pendingWrite: ((error?: Error | null) => void) | undefined;
  port.write = (data, callback) => {
    port.writes.push(Buffer.from(data));
    if (port.writes.length === 1) {
      requestId = /"request_id":"([^"]+)"/.exec(data.toString("utf8"))?.[1] ?? "";
      callback();
    } else if (port.writes.length === 2) {
      pendingWrite = callback;
      port.emit(
        "data",
        Buffer.from(JSON.stringify({ request_id: requestId, ok: true, value: 7 }) + "\n"),
      );
    } else {
      callback();
    }
    return true;
  };
  port.close = (callback) => {
    port.isOpen = false;
    pendingWrite?.(null);
    port.emit("error", new Error("late write failure"));
    callback();
  };

  const response = await requestDeviceOnPort(
    port as unknown as SerialPort,
    { cmd: "login", pad: "x".repeat(200) },
    1_000,
  );
  assert.equal(response.value, 7);
  assert.equal(port.writes.length, 2);
  assert.equal(port.drains, 1);
  assert.equal(port.listenerCount("data"), 0);
  assert.equal(port.listenerCount("close"), 0);
  assert.equal(port.listenerCount("error"), 1);
});

test("fails fast when the serial port closes while waiting for a response", async () => {
  const port = new FakePort();
  let firstWrite: (() => void) | undefined;
  const wrote = new Promise<void>((resolve) => {
    firstWrite = resolve;
  });
  port.onWrite = () => firstWrite?.();

  const pending = requestDeviceOnPort(port as unknown as SerialPort, { cmd: "status" }, 5_000);
  await wrote;
  port.isOpen = false;
  port.emit("close", new Error("device removed"));
  await assert.rejects(pending, /已断开/);
});

test("times out with the request details and closes the port once", async () => {
  const port = new FakePort();
  let closes = 0;
  const originalClose = port.close.bind(port);
  port.close = (callback) => {
    closes += 1;
    originalClose(callback);
  };

  await assert.rejects(
    requestDeviceOnPort(port as unknown as SerialPort, { cmd: "status" }, 50),
    /等待设备响应超时.*命令：status.*有效载荷：\d+ B.*已发送：1 次/,
  );
  assert.equal(closes, 1);
});
