import { describe, expect, it } from "vitest";
import { cleanupLockTargets } from "./cleanup-policy";

describe("cleanupLockTargets", () => {
  it.each([null, undefined])("returns no targets for %s SAN", (sans) => {
    expect(cleanupLockTargets(sans)).toEqual([]);
  });

  it("returns no targets for an empty SAN list", () => {
    expect(cleanupLockTargets([])).toEqual([]);
  });

  it("drops empty domain entries so a lockless certificate is skipped", () => {
    expect(cleanupLockTargets(["", ""])).toEqual([]);
  });

  it("keeps valid domains even when the certificate material is empty", () => {
    expect(cleanupLockTargets(["example.com"])).toEqual(["example.com"]);
  });

  it("deduplicates repeated domains to avoid re-acquiring the same lock", () => {
    expect(cleanupLockTargets(["a.example.com", "a.example.com"])).toEqual([
      "a.example.com",
    ]);
  });

  it("ignores empty entries while keeping real ones", () => {
    expect(
      cleanupLockTargets(["", "a.example.com", "*.b.example.com"]),
    ).toEqual(["a.example.com", "*.b.example.com"]);
  });
});
