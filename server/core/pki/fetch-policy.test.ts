import { describe, expect, it } from "vitest";
import { FETCH_THROTTLE_MS, shouldAdvanceFetch } from "./fetch-policy";

const now = new Date("2026-06-01T12:00:00.000Z").getTime();
const DAY = FETCH_THROTTLE_MS;

describe("FETCH_THROTTLE_MS", () => {
  it("is 24 hours", () => {
    expect(FETCH_THROTTLE_MS).toBe(24 * 60 * 60 * 1000);
  });
});

describe("shouldAdvanceFetch", () => {
  it.each([null, undefined])(
    "advances when no previous fetch (%s)",
    (current) => {
      expect(shouldAdvanceFetch(now, current)).toBe(true);
    },
  );

  it("advances for an unparsable previous value", () => {
    expect(shouldAdvanceFetch(now, "not-a-date")).toBe(true);
  });

  it("advances exactly one millisecond past 24 hours", () => {
    const current = new Date(now - DAY - 1).toISOString();
    expect(shouldAdvanceFetch(now, current)).toBe(true);
  });

  it("does not advance at exactly 24 hours", () => {
    const current = new Date(now - DAY).toISOString();
    expect(shouldAdvanceFetch(now, current)).toBe(false);
  });

  it("does not advance one millisecond inside 24 hours", () => {
    const current = new Date(now - DAY + 1).toISOString();
    expect(shouldAdvanceFetch(now, current)).toBe(false);
  });

  it("does not advance for a very recent fetch", () => {
    const current = new Date(now - 1000).toISOString();
    expect(shouldAdvanceFetch(now, current)).toBe(false);
  });

  it("does not advance for a future timestamp", () => {
    const current = new Date(now + DAY).toISOString();
    expect(shouldAdvanceFetch(now, current)).toBe(false);
  });
});
