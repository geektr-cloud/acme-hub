import { describe, expect, it, vi } from "vitest";
import { createRetainedSingleflight } from "./singleflight";

describe("retained singleflight", () => {
  it("shares concurrent work and retains the successful Promise", async () => {
    let resolve!: (value: string) => void;
    const task = vi.fn(
      () =>
        new Promise<string>((resolvePromise) => {
          resolve = resolvePromise;
        }),
    );
    const run = createRetainedSingleflight(task);

    const first = run();
    expect(run()).toBe(first);
    expect(task).toHaveBeenCalledTimes(1);

    resolve("ready");
    await expect(first).resolves.toBe("ready");
    expect(run()).toBe(first);
    expect(task).toHaveBeenCalledTimes(1);
  });

  it("clears only a failed Promise so the next call retries", async () => {
    const failure = new Error("network failed");
    const task = vi
      .fn<() => Promise<string>>()
      .mockReturnValueOnce(Promise.reject(failure))
      .mockResolvedValueOnce("ready");
    const run = createRetainedSingleflight(task);

    const first = run();
    expect(run()).toBe(first);
    await expect(first).rejects.toBe(failure);

    const retry = run();
    expect(retry).not.toBe(first);
    await expect(retry).resolves.toBe("ready");
    expect(task).toHaveBeenCalledTimes(2);
    expect(run()).toBe(retry);
  });
});
