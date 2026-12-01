import { describe, expect, it } from "vitest";
import { ownsEveryLock } from "./ownership";

describe("ownsEveryLock", () => {
  const owner = "run-a";

  it("treats an empty request as trivially satisfied", () => {
    expect(ownsEveryLock([], [], owner)).toBe(true);
  });

  it("succeeds when every requested id is owned", () => {
    expect(
      ownsEveryLock(
        ["id-1", "id-2"],
        [
          { id: "id-1", owner },
          { id: "id-2", owner },
        ],
        owner,
      ),
    ).toBe(true);
  });

  it("succeeds for same-owner reentry even with other unrelated rows", () => {
    expect(
      ownsEveryLock(
        ["id-1"],
        [
          { id: "id-1", owner },
          { id: "id-2", owner: "run-b" },
        ],
        owner,
      ),
    ).toBe(true);
  });

  it("fails when any requested id is held by another owner", () => {
    expect(
      ownsEveryLock(
        ["id-1", "id-2"],
        [
          { id: "id-1", owner },
          { id: "id-2", owner: "run-b" },
        ],
        owner,
      ),
    ).toBe(false);
  });

  it("fails when a requested id is missing", () => {
    expect(
      ownsEveryLock(["id-1", "id-2"], [{ id: "id-1", owner }], owner),
    ).toBe(false);
  });

  it("reports failure for both owners after an interleaved partial acquisition", () => {
    // 交错插入后共享视图：每个 owner 只拿到一部分锁，双方回读都必须判失败。
    const rows = [
      { id: "id-1", owner: "run-a" },
      { id: "id-2", owner: "run-b" },
    ];
    const requested = ["id-1", "id-2"];
    expect(ownsEveryLock(requested, rows, "run-a")).toBe(false);
    expect(ownsEveryLock(requested, rows, "run-b")).toBe(false);
  });
});
