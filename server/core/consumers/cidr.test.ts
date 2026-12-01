import { describe, expect, it } from "vitest";
import {
  isSourceAllowed,
  normalizeCidrList,
  normalizeSourceCidr,
} from "./cidr";
import { upsert } from "./schema";

describe("normalizeSourceCidr", () => {
  it("裸 IPv4 补 /32", () => {
    expect(normalizeSourceCidr("10.0.0.5")).toBe("10.0.0.5/32");
  });

  it("裸 IPv6 补 /128 并压缩为小写", () => {
    expect(normalizeSourceCidr("2001:DB8::1")).toBe("2001:db8::1/128");
  });

  it("IPv4 网段归一到网络起点", () => {
    expect(normalizeSourceCidr("10.0.0.5/24")).toBe("10.0.0.0/24");
  });

  it("IPv6 网段归一并压缩", () => {
    expect(normalizeSourceCidr("2001:db8:0:0::1/64")).toBe("2001:db8::/64");
  });

  it("忽略首尾空白", () => {
    expect(normalizeSourceCidr("  192.0.2.1  ")).toBe("192.0.2.1/32");
  });

  it.each(["", "   ", "not-an-ip", "1.2.3.4/33", "010.0.0.1", "999.1.1.1"])(
    "非法输入 %s 返回 null",
    (value) => {
      expect(normalizeSourceCidr(value)).toBeNull();
    },
  );
});

describe("normalizeCidrList", () => {
  it("空列表", () => {
    expect(normalizeCidrList([])).toEqual({ values: [], invalidIndices: [] });
  });

  it("裸地址与 /32 视为同一规则并去重", () => {
    expect(normalizeCidrList(["10.0.0.1", "10.0.0.1/32"])).toEqual({
      values: ["10.0.0.1/32"],
      invalidIndices: [],
    });
  });

  it("同一网段的不同主机地址归一去重", () => {
    expect(
      normalizeCidrList(["10.0.0.0/24", "10.0.0.5/24", "10.0.0.255/24"]),
    ).toEqual({
      values: ["10.0.0.0/24"],
      invalidIndices: [],
    });
  });

  it("保留有效值顺序并报告非法下标", () => {
    expect(normalizeCidrList(["10.0.0.1", "nope", "2001:DB8::/32"])).toEqual({
      values: ["10.0.0.1/32", "2001:db8::/32"],
      invalidIndices: [1],
    });
  });
});

describe("isSourceAllowed", () => {
  it("空列表不限制来源", () => {
    expect(isSourceAllowed([], undefined)).toBe(true);
    expect(isSourceAllowed([], "203.0.113.1")).toBe(true);
  });

  it("列表缺失视为损坏配置并拒绝", () => {
    expect(isSourceAllowed(null, "10.0.0.1")).toBe(false);
    expect(isSourceAllowed(undefined, "10.0.0.1")).toBe(false);
  });

  it("IPv4 命中与未命中", () => {
    const rules = ["10.0.0.0/24"];
    expect(isSourceAllowed(rules, "10.0.0.1")).toBe(true);
    expect(isSourceAllowed(rules, "10.0.1.1")).toBe(false);
  });

  it("IPv4 网络边界包含首尾地址", () => {
    const rules = ["10.0.0.0/24"];
    expect(isSourceAllowed(rules, "10.0.0.0")).toBe(true);
    expect(isSourceAllowed(rules, "10.0.0.255")).toBe(true);
    expect(isSourceAllowed(rules, "10.0.1.0")).toBe(false);
  });

  it("裸 IP 规则只匹配该地址", () => {
    const rules = ["10.0.0.5"];
    expect(isSourceAllowed(rules, "10.0.0.5")).toBe(true);
    expect(isSourceAllowed(rules, "10.0.0.6")).toBe(false);
  });

  it("IPv6 命中与未命中", () => {
    const rules = ["2001:db8::/32"];
    expect(isSourceAllowed(rules, "2001:db8::1")).toBe(true);
    expect(isSourceAllowed(rules, "2001:db8:ffff::1")).toBe(true);
    expect(isSourceAllowed(rules, "2001:db9::1")).toBe(false);
  });

  it("任一持久化规则非法即 fail closed", () => {
    const rules = ["10.0.0.0/8", "not-a-cidr"];
    expect(isSourceAllowed(rules, "10.1.2.3")).toBe(false);
  });

  it("多条规则任一命中即通过", () => {
    const rules = ["10.0.0.0/8", "2001:db8::/32"];
    expect(isSourceAllowed(rules, "10.1.2.3")).toBe(true);
    expect(isSourceAllowed(rules, "2001:db8::1")).toBe(true);
    expect(isSourceAllowed(rules, "192.0.2.1")).toBe(false);
  });

  it("规则非空时缺失来源 IP 拒绝", () => {
    const rules = ["10.0.0.0/24"];
    expect(isSourceAllowed(rules, undefined)).toBe(false);
    expect(isSourceAllowed(rules, null)).toBe(false);
    expect(isSourceAllowed(rules, "   ")).toBe(false);
  });

  it("非法来源 IP 拒绝", () => {
    const rules = ["10.0.0.0/24"];
    expect(isSourceAllowed(rules, "not-an-ip")).toBe(false);
    expect(isSourceAllowed(rules, "10.0.0.1/24")).toBe(false);
    expect(isSourceAllowed(rules, "10.0.0.1:443")).toBe(false);
  });

  it("不跨 IPv4/IPv6 匹配", () => {
    expect(isSourceAllowed(["0.0.0.0/0"], "::1")).toBe(false);
    expect(isSourceAllowed(["::/0"], "10.0.0.1")).toBe(false);
  });
});

describe("consumer upsert schema allowCidrs", () => {
  const base = {
    id: "",
    name: "test",
    description: "",
    token: "token",
    allow: [],
    acmeAccountId: null,
  };

  it("保存规范化并去重后的网络地址", () => {
    const result = upsert.body.safeParse({
      ...base,
      allowCidrs: ["10.0.0.5", "10.0.0.5/32", "2001:DB8::/32"],
    });
    expect(result.success).toBe(true);
    if (!result.success) return;
    expect(result.data.allowCidrs).toEqual(["10.0.0.5/32", "2001:db8::/32"]);
  });

  it("空列表合法", () => {
    const result = upsert.body.safeParse({ ...base, allowCidrs: [] });
    expect(result.success).toBe(true);
  });

  it("非法 CIDR 以中文 issue 暴露到表单字段", () => {
    const result = upsert.body.safeParse({
      ...base,
      allowCidrs: ["10.0.0.1/32", "not-a-cidr"],
    });
    expect(result.success).toBe(false);
    if (result.success) return;
    const issue = result.error.issues.find(
      (item) => item.path[0] === "allowCidrs" && item.path[1] === 1,
    );
    expect(issue?.message).toContain("CIDR 格式不正确");
  });
});
