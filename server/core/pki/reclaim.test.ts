import { describe, expect, it } from "vitest";
import {
  DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS,
  MAX_CERTIFICATE_RECLAIM_WAIT_DAYS,
  certificateReclaimCutoff,
  parseCertificateReclaimWaitDays,
} from "./reclaim";

describe("parseCertificateReclaimWaitDays", () => {
  it("uses 180 days as the default", () => {
    expect(DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS).toBe(180);
    expect(MAX_CERTIFICATE_RECLAIM_WAIT_DAYS).toBe(3650);
  });

  it.each([null, undefined, "", "   "])(
    "falls back to the default for empty input %s",
    (raw) => {
      expect(parseCertificateReclaimWaitDays(raw)).toBe(
        DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS,
      );
    },
  );

  it.each([
    { raw: "1", expected: 1 },
    { raw: "180", expected: 180 },
    { raw: " 90 ", expected: 90 },
    { raw: "3650", expected: 3650 },
  ])("accepts positive integer $raw", ({ raw, expected }) => {
    expect(parseCertificateReclaimWaitDays(raw)).toBe(expected);
  });

  it.each([
    "0",
    "-1",
    "1.0",
    "1.5",
    "abc",
    "NaN",
    "Infinity",
    "1e2",
    "0x10",
    "3651",
  ])("falls back to the default for invalid input %s", (raw) => {
    expect(parseCertificateReclaimWaitDays(raw)).toBe(
      DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS,
    );
  });
});

describe("certificateReclaimCutoff", () => {
  it("subtracts exact 24-hour days in UTC and preserves milliseconds", () => {
    expect(
      certificateReclaimCutoff(new Date("2026-01-31T23:59:59.987Z"), 30),
    ).toBe("2026-01-01T23:59:59.987Z");
  });

  it("handles leap-day boundaries without local-time arithmetic", () => {
    expect(
      certificateReclaimCutoff(new Date("2024-03-01T00:00:00.001Z"), 1),
    ).toBe("2024-02-29T00:00:00.001Z");
  });

  it("defaults to 180 days from now", () => {
    expect(
      certificateReclaimCutoff(
        new Date("2026-07-01T00:00:00.000Z"),
        DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS,
      ),
    ).toBe("2026-01-02T00:00:00.000Z");
  });
});
