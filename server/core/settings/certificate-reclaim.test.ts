import { describe, expect, it } from "vitest";
import {
  DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS,
  parseCertificateReclaimWaitDays,
} from "../pki/reclaim";
import { KEYS, settings } from "./schema";

describe("certificate_reclaim_wait_days setting", () => {
  it("is exposed as a public string setting", () => {
    expect(KEYS).toContain("certificate_reclaim_wait_days");
    expect(
      settings.parse({
        renew_window_ratio: "0.66",
        log_retention_days: "30",
        certificate_reclaim_wait_days: "180",
      }).certificate_reclaim_wait_days,
    ).toBe("180");
  });

  it("falls back to 180 days for an empty value", () => {
    expect(parseCertificateReclaimWaitDays("")).toBe(
      DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS,
    );
    expect(DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS).toBe(180);
  });
});
