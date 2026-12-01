import { describe, expect, it, vi } from "vitest";
import { createCompletionGuard } from "./completion-guard";

describe("createCompletionGuard", () => {
  it("confirms once per certHash when completed is forwarded repeatedly", async () => {
    const confirmHash = vi.fn(async () => {});
    const guard = createCompletionGuard(confirmHash);

    await guard.onEvent({ type: "completed" }, "hash-a");
    await guard.onEvent({ type: "completed" }, "hash-a");
    await guard.onEvent({ type: "completed" }, "hash-a");

    expect(confirmHash).toHaveBeenCalledTimes(1);
    expect(confirmHash).toHaveBeenCalledWith("hash-a");
  });

  it("confirms each distinct certHash separately instead of reusing one id", async () => {
    const confirmedHashes: string[] = [];
    const guard = createCompletionGuard(async (hash) => {
      confirmedHashes.push(hash);
    });

    await guard.onEvent({ type: "completed" }, "request-hash");
    await guard.onEvent({ type: "completed" }, "overlapping-owner-hash");
    await guard.onEvent({ type: "completed" }, "request-hash");

    expect(confirmedHashes).toEqual(["request-hash", "overlapping-owner-hash"]);
  });

  it("does not confirm non-completed events", async () => {
    const confirmHash = vi.fn(async () => {});
    const guard = createCompletionGuard(confirmHash);

    await guard.onEvent({ type: "started" }, "hash-a");
    await guard.onEvent({ type: "decision" }, "hash-a");
    await guard.onEvent({ type: "challenge" }, "hash-a");
    await guard.onEvent({ type: "issued" }, "hash-a");
    await guard.onEvent({ type: "failed" }, "hash-a");

    expect(confirmHash).not.toHaveBeenCalled();
  });

  it("shares deduplication between explicit confirm and forwarded events", async () => {
    const confirmHash = vi.fn(async () => {});
    const guard = createCompletionGuard(confirmHash);

    await guard.confirm("hash-a");
    await guard.onEvent({ type: "completed" }, "hash-a");
    await guard.confirm("hash-a");

    expect(confirmHash).toHaveBeenCalledTimes(1);
  });

  it("does not mark a certHash confirmed when the confirmation fails", async () => {
    const confirmHash = vi
      .fn<(hash: string) => Promise<void>>()
      .mockRejectedValueOnce(new Error("certificate is no longer available"))
      .mockResolvedValueOnce(undefined);
    const guard = createCompletionGuard(confirmHash);

    await expect(guard.confirm("hash-a")).rejects.toThrow(
      "certificate is no longer available",
    );
    await guard.confirm("hash-a");

    expect(confirmHash).toHaveBeenCalledTimes(2);
  });
});
