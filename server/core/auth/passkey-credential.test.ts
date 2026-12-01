import { describe, expect, it } from "vitest";
import {
  allowsAnonymousRegistration,
  decidePasskeyRegistration,
  isRootRegistration,
  parseRegistration,
  parseRegistrationCredential,
  parseStoredPasskeyCredentials,
  passkeyCredentialSettingKey,
  PASSKEY_SETTING_KEY,
  PASSKEY_SETTING_PREFIX,
  serializePasskeyCredential,
  type StoredPasskeyCredentialRow,
} from "./passkey-credential";
import {
  parsePasskeyCredentialMetadata,
  passkeyMetadataSettingKey,
  type PasskeyRegistrationMetadata,
} from "./passkey-metadata";

const credentialId = (value: string): string =>
  Buffer.from(value).toString("base64url");

/** COSE EC2 / ES256 / P-256 map，避免测试依赖 Cloudflare 或额外包。 */
const cosePublicKey = (fill: number): string =>
  Buffer.from([
    0xa5,
    0x01,
    0x02,
    0x03,
    0x26,
    0x20,
    0x01,
    0x21,
    0x58,
    0x20,
    ...new Array<number>(32).fill(fill),
    0x22,
    0x58,
    0x20,
    ...new Array<number>(32).fill(fill + 1),
  ]).toString("base64url");

const credential = {
  id: credentialId("credential-one"),
  publicKey: cosePublicKey(1),
};
const otherCredential = {
  id: credentialId("credential-two"),
  publicKey: cosePublicKey(3),
};

const legacyRow = (
  value = credential,
  createdAt = "2026-01-01T00:00:00.000Z",
): StoredPasskeyCredentialRow => ({
  key: PASSKEY_SETTING_KEY,
  value: serializePasskeyCredential(value),
  createdAt,
});

const credentialRow = (
  value = credential,
  createdAt = "2026-01-02T00:00:00.000Z",
): StoredPasskeyCredentialRow => ({
  key: passkeyCredentialSettingKey(value.id),
  value: serializePasskeyCredential(value),
  createdAt,
});

const registrationBody = (username: string) => ({
  message: `018f2b5c-8d4e-7c3a-9b2d-4e5f60718293:${username}:${credential.id}:${credential.publicKey}`,
  credential: { id: credential.id, public_key: credential.publicKey },
});

const registrationMetadata: PasskeyRegistrationMetadata = {
  aaguid: "00000000-0000-0000-0000-000000000000",
  fmt: "none",
  counter: 0,
  backup_eligible: false,
  backed_up: false,
  device_type: "singleDevice",
};

describe("stored passkey configuration", () => {
  it("treats no legacy or prefixed rows as unconfigured and opens anonymous gates", () => {
    const parsed = parseStoredPasskeyCredentials([]);

    expect(parsed).toEqual({ configured: false, credentials: [] });
    expect(allowsAnonymousRegistration(parsed)).toBe(true);
  });

  it("reads a valid legacy credential and closes anonymous gates", () => {
    const parsed = parseStoredPasskeyCredentials([legacyRow()]);

    expect(parsed).toEqual({
      configured: true,
      credentials: [
        {
          ...credential,
          createdAt: "2026-01-01T00:00:00.000Z",
          settingKeys: [PASSKEY_SETTING_KEY],
        },
      ],
    });
    expect(allowsAnonymousRegistration(parsed)).toBe(false);
  });

  it("keeps corrupt metadata sidecars outside the authentication key namespace", () => {
    const metadataKey = passkeyMetadataSettingKey(credential.id);
    expect(metadataKey.startsWith(PASSKEY_SETTING_PREFIX)).toBe(false);
    expect(parsePasskeyCredentialMetadata("{not-json")).toBeUndefined();

    // 认证查询只选择 legacy / passkey_credential:<id>，坏 sidecar 不参与解析。
    expect(parseStoredPasskeyCredentials([legacyRow()])).toEqual({
      configured: true,
      credentials: [
        {
          ...credential,
          createdAt: "2026-01-01T00:00:00.000Z",
          settingKeys: [PASSKEY_SETTING_KEY],
        },
      ],
    });
  });

  it("reads multiple credentials and sorts by createdAt then id", () => {
    const later = credentialRow(credential, "2026-02-01T00:00:00.000Z");
    const earlier = credentialRow(otherCredential, "2026-01-01T00:00:00.000Z");
    const parsed = parseStoredPasskeyCredentials([later, earlier]);

    expect(parsed).toEqual({
      configured: true,
      credentials: [
        {
          ...otherCredential,
          createdAt: earlier.createdAt,
          settingKeys: [passkeyCredentialSettingKey(otherCredential.id)],
        },
        {
          ...credential,
          createdAt: later.createdAt,
          settingKeys: [passkeyCredentialSettingKey(credential.id)],
        },
      ],
    });
  });

  it("deduplicates the same id and public key across legacy and prefixed rows", () => {
    const parsed = parseStoredPasskeyCredentials([
      credentialRow(credential, "2026-02-01T00:00:00.000Z"),
      legacyRow(credential, "2026-01-01T00:00:00.000Z"),
    ]);

    expect(parsed).toEqual({
      configured: true,
      credentials: [
        {
          ...credential,
          createdAt: "2026-01-01T00:00:00.000Z",
          settingKeys: [
            PASSKEY_SETTING_KEY,
            passkeyCredentialSettingKey(credential.id),
          ].sort(),
        },
      ],
    });
  });

  it("fails closed when the same id has different public keys", () => {
    const parsed = parseStoredPasskeyCredentials([
      legacyRow(),
      credentialRow({
        ...credential,
        publicKey: otherCredential.publicKey,
      }),
    ]);

    expect(parsed).toEqual({ configured: true, credentials: null });
    expect(allowsAnonymousRegistration(parsed)).toBe(false);
  });

  it("fails closed for malformed JSON, invalid COSE and wrong shapes", () => {
    const invalidValues = [
      "{not-json",
      "null",
      JSON.stringify({ id: credential.id, public_key: "AQID" }),
      JSON.stringify({ id: credential.id }),
    ];

    for (const value of invalidValues) {
      const parsed = parseStoredPasskeyCredentials([{ ...legacyRow(), value }]);
      expect(parsed).toEqual({ configured: true, credentials: null });
      expect(allowsAnonymousRegistration(parsed)).toBe(false);
    }
  });

  it("fails closed for a key/id mismatch or any corrupt row beside valid rows", () => {
    const mismatch = parseStoredPasskeyCredentials([
      {
        ...credentialRow(),
        key: passkeyCredentialSettingKey(otherCredential.id),
      },
    ]);
    const mixed = parseStoredPasskeyCredentials([
      credentialRow(),
      { ...credentialRow(otherCredential), value: "{not-json" },
    ]);

    expect(mismatch).toEqual({ configured: true, credentials: null });
    expect(mixed).toEqual({ configured: true, credentials: null });
  });
});

describe("PGP credential registration decisions", () => {
  it("inserts while no credential exists", () => {
    expect(
      decidePasskeyRegistration(parseStoredPasskeyCredentials([]), credential),
    ).toBe("insert");
  });

  it("accepts an idempotent retry with exactly the same legacy credential", () => {
    const configuration = parseStoredPasskeyCredentials([legacyRow()]);
    expect(decidePasskeyRegistration(configuration, credential)).toBe(
      "idempotent",
    );
  });

  it("allows a different id beside legacy or prefixed credentials", () => {
    for (const rows of [[legacyRow()], [credentialRow()]]) {
      const configuration = parseStoredPasskeyCredentials(rows);
      expect(decidePasskeyRegistration(configuration, otherCredential)).toBe(
        "insert",
      );
    }
  });

  it("rejects the same id with a different public key", () => {
    const configuration = parseStoredPasskeyCredentials([credentialRow()]);
    expect(
      decidePasskeyRegistration(configuration, {
        ...credential,
        publicKey: otherCredential.publicKey,
      }),
    ).toBe("conflict");
  });

  it("rejects every registration against corrupted configured storage", () => {
    const configuration = parseStoredPasskeyCredentials([
      { ...legacyRow(), value: "{not-json" },
    ]);
    expect(decidePasskeyRegistration(configuration, credential)).toBe(
      "corrupt",
    );
    expect(decidePasskeyRegistration(configuration, otherCredential)).toBe(
      "corrupt",
    );
  });

  it("extracts the exact validated credential from a cloned registration body", () => {
    expect(
      parseRegistrationCredential({
        credential: { id: credential.id, public_key: credential.publicKey },
      }),
    ).toEqual(credential);
  });

  it("parses legacy registration bodies without inventing metadata", () => {
    expect(parseRegistration(registrationBody("root"))).toEqual({ credential });
  });

  it("extracts validated registration metadata beside the same credential", () => {
    expect(
      parseRegistration({
        ...registrationBody("root"),
        metadata: registrationMetadata,
      }),
    ).toEqual({ credential, metadata: registrationMetadata });
    expect(
      parseRegistration({
        ...registrationBody("root"),
        metadata: { ...registrationMetadata, counter: -1 },
      }),
    ).toBeUndefined();
  });

  it("accepts the fixed root username after the inner route verified the proof", () => {
    expect(isRootRegistration(registrationBody("root"), credential)).toBe(true);
  });

  it("rejects alice and every other non-root username", () => {
    for (const username of ["alice", "alice:root", "root:alice", " root"]) {
      expect(isRootRegistration(registrationBody(username), credential)).toBe(
        false,
      );
    }
  });
});
