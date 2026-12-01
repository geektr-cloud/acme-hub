import { describe, expect, it } from "vitest";
import {
  ACCOUNT_FILTER_UNBOUND,
  ACCOUNT_FILTER_UNKNOWN,
  acmeAccountFacetOptions,
  classifyAccountRef,
  consumerFacetOptions,
  entityDisplayState,
  entityFacetLabel,
  logItem,
  parseAccountFilter,
  shortLogId,
  type LogFacets,
} from "./logs/schema";

describe("parseAccountFilter", () => {
  it.each([null, undefined, "", "   "])(
    "treats empty input %s as no filter",
    (raw) => {
      expect(parseAccountFilter(raw)).toBeNull();
    },
  );

  it("parses explicit unknown state", () => {
    expect(parseAccountFilter(ACCOUNT_FILTER_UNKNOWN)).toEqual({
      kind: "unknown",
    });
    expect(parseAccountFilter(" unknown ")).toEqual({ kind: "unknown" });
  });

  it("parses explicit unbound state", () => {
    expect(parseAccountFilter(ACCOUNT_FILTER_UNBOUND)).toEqual({
      kind: "unbound",
    });
    expect(parseAccountFilter(" unbound ")).toEqual({ kind: "unbound" });
  });

  it("parses an actual account id", () => {
    const id = "0190a5c2-1111-7abc-8def-0123456789ab";
    expect(parseAccountFilter(id)).toEqual({ kind: "id", id });
  });

  it("does not trim the middle of a real id", () => {
    const id = "0190a5c2-1111-7abc-8def-0123456789ab";
    expect(parseAccountFilter(`${id} `)).toEqual({ kind: "id", id });
  });
});

describe("classifyAccountRef", () => {
  const id = "0190a5c2-1111-7abc-8def-0123456789ab";

  it("null id is unknown regardless of joined name", () => {
    expect(classifyAccountRef(null, null)).toEqual({ kind: "unknown" });
  });

  it("empty id is unbound even when a name could exist", () => {
    expect(classifyAccountRef("", null)).toEqual({ kind: "unbound" });
    expect(classifyAccountRef("", "ignored")).toEqual({ kind: "unbound" });
  });

  it("actual id with null name is deleted", () => {
    expect(classifyAccountRef(id, null)).toEqual({
      kind: "actual",
      id,
      state: "deleted",
    });
  });

  it("actual id with empty name is unnamed, not deleted", () => {
    expect(classifyAccountRef(id, "")).toEqual({
      kind: "actual",
      id,
      state: "unnamed",
    });
  });

  it("actual id with a name is resolved", () => {
    expect(classifyAccountRef(id, "主账户")).toEqual({
      kind: "actual",
      id,
      state: "resolved",
    });
  });
});

describe("entityDisplayState", () => {
  it("maps null/empty/non-empty names to deleted/unnamed/resolved", () => {
    expect(entityDisplayState(null)).toBe("deleted");
    expect(entityDisplayState("")).toBe("unnamed");
    expect(entityDisplayState("账户")).toBe("resolved");
  });
});

describe("shortLogId", () => {
  it("returns the trailing characters used to disambiguate UUIDv7 ids", () => {
    expect(shortLogId("0190a5c2-1111-7abc-8def-0123456789ab")).toBe("456789ab");
  });

  it("keeps the whole value when size is 0", () => {
    expect(shortLogId("abc", 0)).toBe("abc");
  });
});

describe("entityFacetLabel", () => {
  const id = "0190a5c2-1111-7abc-8def-0123456789ab";

  it("uses the current name when resolved", () => {
    expect(entityFacetLabel(id, "主账户")).toBe("主账户");
  });

  it("marks unnamed entities with a short id", () => {
    expect(entityFacetLabel(id, "")).toBe(`未命名（${shortLogId(id)}）`);
  });

  it("marks deleted entities with a short id", () => {
    expect(entityFacetLabel(id, null)).toBe(`（已删除）${shortLogId(id)}`);
  });
});

describe("facet options", () => {
  const accountId = "0190a5c2-1111-7abc-8def-0123456789ab";
  const consumerId = "0190a5c2-2222-7abc-8def-0123456789ab";

  const facets: LogFacets = {
    consumers: [
      { id: consumerId, name: "部署机器人" },
      { id: "0190a5c2-3333-7abc-8def-0123456789ab", name: null },
    ],
    acmeAccounts: [
      { id: accountId, name: "主账户" },
      { id: "0190a5c2-4444-7abc-8def-0123456789ab", name: null },
    ],
    hasUnknownAccount: true,
    hasUnboundAccount: true,
  };

  it("renders consumer facets with deleted short-id fallback", () => {
    expect(consumerFacetOptions(facets)).toEqual([
      { value: consumerId, label: "部署机器人" },
      {
        value: "0190a5c2-3333-7abc-8def-0123456789ab",
        label: "（已删除）456789ab",
      },
    ]);
  });

  it("appends unknown and unbound account options only when present", () => {
    expect(acmeAccountFacetOptions(facets)).toEqual([
      { value: accountId, label: "主账户" },
      {
        value: "0190a5c2-4444-7abc-8def-0123456789ab",
        label: "（已删除）456789ab",
      },
      { value: ACCOUNT_FILTER_UNKNOWN, label: "未知" },
      { value: ACCOUNT_FILTER_UNBOUND, label: "未绑定" },
    ]);
  });

  it("omits unknown/unbound options when absent", () => {
    expect(
      acmeAccountFacetOptions({
        ...facets,
        hasUnknownAccount: false,
        hasUnboundAccount: false,
      }),
    ).toEqual([
      { value: accountId, label: "主账户" },
      {
        value: "0190a5c2-4444-7abc-8def-0123456789ab",
        label: "（已删除）456789ab",
      },
    ]);
  });
});

describe("logItem schema", () => {
  it("carries the event-time account id and current joined name", () => {
    const parsed = logItem.parse({
      id: "0190a5c2-1111-7abc-8def-0123456789ab",
      consumerId: "0190a5c2-2222-7abc-8def-0123456789ab",
      consumerName: null,
      acmeAccountId: "",
      acmeAccountName: null,
      event: "certificate.issue",
      description: "获取证书",
      createdAt: "2026-01-01T00:00:00.000Z",
    });

    expect(parsed.acmeAccountId).toBe("");
    expect(parsed.acmeAccountName).toBeNull();
    expect(parsed.consumerName).toBeNull();
  });
});
