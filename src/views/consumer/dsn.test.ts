import { describe, expect, it } from "vitest";
import { formatAcmeHubDsn } from "./dsn";

const consumerId = "018f2f7a-8a4b-7c2d-9e1f-123456789abc";

describe("formatAcmeHubDsn", () => {
  it("uses the production HTTPS host", () => {
    expect(
      formatAcmeHubDsn(consumerId, "secret", "https://acme.geektr.cloud/"),
    ).toBe(`acmehub://${consumerId}:secret@acme.geektr.cloud`);
  });

  it("preserves an explicit port", () => {
    expect(
      formatAcmeHubDsn(consumerId, "secret", "http://localhost:5173"),
    ).toBe(`acmehub://${consumerId}:secret@localhost:5173`);
  });

  it("preserves IPv6 brackets and port", () => {
    expect(
      formatAcmeHubDsn(consumerId, "secret", "https://[2001:db8::1]:8443"),
    ).toBe(`acmehub://${consumerId}:secret@[2001:db8::1]:8443`);
  });

  it("percent-encodes userinfo delimiters and non-unreserved characters", () => {
    expect(
      formatAcmeHubDsn(
        consumerId,
        "a:b@c/d?e#f%g h+i&j=k!'()*",
        "https://acme.geektr.cloud",
      ),
    ).toBe(
      `acmehub://${consumerId}:a%3Ab%40c%2Fd%3Fe%23f%25g%20h%2Bi%26j%3Dk%21%27%28%29%2A@acme.geektr.cloud`,
    );
  });
});
