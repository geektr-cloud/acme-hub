import { describe, it, expect } from "vitest";
import { mergeCertificateDomains } from "./domains";

describe("mergeCertificateDomains", () => {
  it("merges common name and SAN entries", () => {
    expect(
      mergeCertificateDomains("example.com", [
        "www.example.com",
        "api.example.com",
      ]),
    ).toEqual(["example.com", "api.example.com", "www.example.com"]);
  });

  it("normalizes to lowercase", () => {
    expect(mergeCertificateDomains("Example.COM", ["WWW.Example.com"])).toEqual(
      ["example.com", "www.example.com"],
    );
  });

  it("dedupes case-insensitively, keeping one lowercase entry", () => {
    expect(
      mergeCertificateDomains("Example.com", [
        "example.com",
        "EXAMPLE.com",
        "www.example.com",
      ]),
    ).toEqual(["example.com", "www.example.com"]);
  });

  it("drops empty entries", () => {
    expect(mergeCertificateDomains("", ["   ", "example.com"])).toEqual([
      "example.com",
    ]);
  });

  it("orders by reversed domain components", () => {
    // Reversed: com.example.a.b, com.example.b.a, com.example.
    // Plain string order would put "a.b.example.com" first.
    expect(
      mergeCertificateDomains("", [
        "b.a.example.com",
        "a.b.example.com",
        "example.com",
      ]),
    ).toEqual(["example.com", "b.a.example.com", "a.b.example.com"]);
  });

  it("groups parent domain and its children before the next domain", () => {
    // Reversed: com.example, com.example.a, com.example.www,
    //           net.example, net.example.a
    expect(
      mergeCertificateDomains("example.com", [
        "a.example.net",
        "www.example.com",
        "a.example.com",
        "example.net",
      ]),
    ).toEqual([
      "example.com",
      "a.example.com",
      "www.example.com",
      "example.net",
      "a.example.net",
    ]);
  });

  it("keeps wildcard entries unchanged apart from lowercasing", () => {
    expect(mergeCertificateDomains("*.Example.com", ["example.com"])).toEqual([
      "example.com",
      "*.example.com",
    ]);
  });

  it("places wildcard after the apex and before named children", () => {
    // Reversed: com.example, com.example.*, com.example.a, com.example.z
    expect(
      mergeCertificateDomains("example.com", [
        "*.example.com",
        "a.example.com",
        "z.example.com",
      ]),
    ).toEqual([
      "example.com",
      "*.example.com",
      "a.example.com",
      "z.example.com",
    ]);
  });

  it("places a nested wildcard after its own parent", () => {
    // Reversed: cn.anitya.staging, cn.anitya.staging.*, cn.anitya.staging.a
    expect(
      mergeCertificateDomains("staging.anitya.cn", [
        "*.staging.anitya.cn",
        "a.staging.anitya.cn",
      ]),
    ).toEqual([
      "staging.anitya.cn",
      "*.staging.anitya.cn",
      "a.staging.anitya.cn",
    ]);
  });

  it("sorts the staging.anitya.cn example by reversed components", () => {
    // Reversed: cn.anitya.apple, cn.anitya.staging, cn.anitya.staging.*
    expect(
      mergeCertificateDomains("staging.anitya.cn", [
        "*.staging.anitya.cn",
        "apple.anitya.cn",
      ]),
    ).toEqual(["apple.anitya.cn", "staging.anitya.cn", "*.staging.anitya.cn"]);
  });

  it("is deterministic regardless of input order", () => {
    const one = mergeCertificateDomains("b.example.com", [
      "a.example.com",
      "c.example.com",
    ]);
    const two = mergeCertificateDomains("c.example.com", [
      "b.example.com",
      "a.example.com",
    ]);
    expect(one).toEqual(two);
    expect(one).toEqual(["a.example.com", "b.example.com", "c.example.com"]);
  });

  it("does not mutate the SAN input", () => {
    const sans = ["B.example.com", "a.example.com"];
    mergeCertificateDomains("c.example.com", sans);
    expect(sans).toEqual(["B.example.com", "a.example.com"]);
  });
});
