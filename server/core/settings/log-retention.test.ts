import { describe, expect, it } from "vitest";
import {
  DEFAULT_LOG_RETENTION_DAYS,
  logRetentionCutoff,
  parseLogRetentionDays,
} from "../logs/schema";
import { KEYS, settings } from "./schema";

describe("log_retention_days setting", () => {
  it("is exposed as a public string setting", () => {
    expect(KEYS).toContain("log_retention_days");
    expect(
      settings.parse({
        renew_window_ratio: "0.66",
        log_retention_days: "30",
        certificate_reclaim_wait_days: "180",
      }).log_retention_days,
    ).toBe("30");
  });
});

describe("parseLogRetentionDays", () => {
  it("uses 30 days as the default", () => {
    expect(DEFAULT_LOG_RETENTION_DAYS).toBe(30);
  });

  it.each([null, undefined, "", "   "])(
    "falls back to the default for empty input %s",
    (raw) => {
      expect(parseLogRetentionDays(raw)).toBe(DEFAULT_LOG_RETENTION_DAYS);
    },
  );

  it.each([
    { raw: "1", expected: 1 },
    { raw: "7", expected: 7 },
    { raw: "30", expected: 30 },
    { raw: " 90 ", expected: 90 },
    { raw: "3650", expected: 3650 },
  ])("accepts positive integer $raw", ({ raw, expected }) => {
    expect(parseLogRetentionDays(raw)).toBe(expected);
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
    expect(parseLogRetentionDays(raw)).toBe(DEFAULT_LOG_RETENTION_DAYS);
  });
});

describe("logRetentionCutoff", () => {
  it("subtracts exact 24-hour days in UTC and preserves milliseconds", () => {
    expect(logRetentionCutoff(new Date("2026-01-31T23:59:59.987Z"), 30)).toBe(
      "2026-01-01T23:59:59.987Z",
    );
  });

  it("handles leap-day boundaries without local-time arithmetic", () => {
    expect(logRetentionCutoff(new Date("2024-03-01T00:00:00.001Z"), 1)).toBe(
      "2024-02-29T00:00:00.001Z",
    );
  });
});
