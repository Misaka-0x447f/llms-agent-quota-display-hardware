import assert from "node:assert/strict";
import test from "node:test";

import { DeviceError } from "../src/errors.js";
import {
  describePortOpenError,
  isUnsupportedControlLineError,
  selectAutoPort,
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
