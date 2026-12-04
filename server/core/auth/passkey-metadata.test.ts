import { describe, expect, it } from "vitest";
import {
  emptyPasskeyCredentialMetadata,
  normalizePasskeyCredentialName,
  parsePasskeyCredentialMetadata,
  renamePasskeyCredentialMetadata,
  serializePasskeyCredentialMetadata,
  type PasskeyRegistrationMetadata,
} from "./passkey-metadata";

const metadata: PasskeyRegistrationMetadata = {
  aaguid: "7409272d-1ff9-4e10-9fc9-ac0019c124fd",
  fmt: "packed",
  counter: 0,
  transports: ["usb", "nfc"],
  backup_eligible: true,
  backed_up: true,
  device_type: "multiDevice",
};

describe("passkey metadata sidecar", () => {
  it("round-trips registration metadata and a nullable name", () => {
    const value = { name: "办公室钥匙", metadata };
    expect(
      parsePasskeyCredentialMetadata(serializePasskeyCredentialMetadata(value)),
    ).toEqual(value);
    expect(
      parsePasskeyCredentialMetadata(
        JSON.stringify({ name: null, metadata: null }),
      ),
    ).toEqual(emptyPasskeyCredentialMetadata());
  });

  it("round-trips a non-RFC AAGUID without applying UUID version rules", () => {
    const value = {
      name: null,
      metadata: {
        ...metadata,
        aaguid: "d548826e-79b4-db40-a3d8-11116f7e8349",
      },
    };

    expect(
      parsePasskeyCredentialMetadata(serializePasskeyCredentialMetadata(value)),
    ).toEqual(value);
  });

  it("rejects malformed or partially valid sidecars as unknown", () => {
    for (const value of [
      "{not-json",
      "null",
      JSON.stringify({ name: "valid", metadata: { counter: 0 } }),
      JSON.stringify({ name: "bad\nname", metadata }),
      JSON.stringify({ name: null, metadata, extra: true }),
    ]) {
      expect(parsePasskeyCredentialMetadata(value)).toBeUndefined();
    }
  });

  it("renames without dropping valid registration metadata", () => {
    expect(
      renamePasskeyCredentialMetadata({ name: "旧名称", metadata }, "新名称"),
    ).toEqual({ name: "新名称", metadata });
    expect(
      renamePasskeyCredentialMetadata({ name: "旧名称", metadata }, null),
    ).toEqual({ name: null, metadata });
  });
});

describe("passkey credential names", () => {
  it("trims names and maps an empty trimmed value to clear", () => {
    expect(normalizePasskeyCredentialName("  我的 YubiKey  ")).toBe(
      "我的 YubiKey",
    );
    expect(normalizePasskeyCredentialName(" \t\n ")).toBeNull();
  });

  it("accepts 100 characters and rejects longer names or control characters", () => {
    expect(normalizePasskeyCredentialName("a".repeat(100))).toBe(
      "a".repeat(100),
    );
    expect(normalizePasskeyCredentialName("a".repeat(101))).toBeUndefined();
    expect(normalizePasskeyCredentialName("bad\u0000name")).toBeUndefined();
    expect(normalizePasskeyCredentialName("bad\nname")).toBeUndefined();
  });
});
