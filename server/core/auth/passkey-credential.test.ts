import { describe, expect, it, vi } from "vitest";
import type { PubKeyPasskeyCompletionInput } from "@geektr.cloud/acrux-auth/server";
import {
  allowsAnonymousRegistration,
  completePasskeyRegistration,
  decidePasskeyRegistration,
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

const registrationMetadata: PasskeyRegistrationMetadata = {
  aaguid: "00000000-0000-0000-0000-000000000000",
  fmt: "none",
  counter: 0,
  backup_eligible: false,
  backed_up: false,
  device_type: "singleDevice",
};

const registrationInput = (
  username = "root",
  metadata?: PasskeyRegistrationMetadata,
): PubKeyPasskeyCompletionInput => ({
  credential,
  proof: {
    uuid: "018f2b5c-8d4e-7c3a-9b2d-4e5f60718293",
    username,
    timestamp: 1_767_225_600_000,
  },
  ...(metadata ? { metadata } : {}),
});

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
});

describe("PGP registration completion", () => {
  it("persists credential before metadata for a root proof", async () => {
    const events: string[] = [];
    const persistCredential = vi.fn(async () => {
      events.push("credential");
      return "stored" as const;
    });
    const persistMetadata = vi.fn(async () => {
      events.push("metadata");
    });

    const result = await completePasskeyRegistration(
      registrationInput("root", registrationMetadata),
      { persistCredential, persistMetadata },
    );

    expect(result).toBe("registered");
    expect(persistCredential).toHaveBeenCalledWith(credential);
    expect(persistMetadata).toHaveBeenCalledWith(
      credential.id,
      registrationMetadata,
    );
    expect(events).toEqual(["credential", "metadata"]);
  });

  it("rejects non-root proofs before any D1 write", async () => {
    const persistCredential = vi.fn(async () => "stored" as const);
    const persistMetadata = vi.fn(async () => undefined);

    for (const username of ["alice", "alice:root", "root:alice", " root"]) {
      await expect(
        completePasskeyRegistration(registrationInput(username), {
          persistCredential,
          persistMetadata,
        }),
      ).resolves.toBe("forbidden");
    }

    expect(persistCredential).not.toHaveBeenCalled();
    expect(persistMetadata).not.toHaveBeenCalled();
  });

  it("omits the sidecar write when completion input has no metadata", async () => {
    const persistCredential = vi.fn(async () => "stored" as const);
    const persistMetadata = vi.fn(async () => undefined);

    await expect(
      completePasskeyRegistration(registrationInput(), {
        persistCredential,
        persistMetadata,
      }),
    ).resolves.toBe("registered");
    expect(persistMetadata).not.toHaveBeenCalled();
  });

  it("maps a persistence conflict and skips metadata", async () => {
    const persistCredential = vi.fn(async () => "conflict" as const);
    const persistMetadata = vi.fn(async () => undefined);

    await expect(
      completePasskeyRegistration(
        registrationInput("root", registrationMetadata),
        { persistCredential, persistMetadata },
      ),
    ).resolves.toBe("conflict");
    expect(persistMetadata).not.toHaveBeenCalled();
  });

  it("propagates corrupt storage and persistence failures for the package to map to 500", async () => {
    const persistMetadata = vi.fn(async () => undefined);
    await expect(
      completePasskeyRegistration(registrationInput(), {
        persistCredential: async () => "corrupt",
        persistMetadata,
      }),
    ).rejects.toThrow("Passkey credential storage is corrupt");
    expect(persistMetadata).not.toHaveBeenCalled();

    await expect(
      completePasskeyRegistration(registrationInput(), {
        persistCredential: async () => {
          throw new Error("D1 credential write failed");
        },
        persistMetadata,
      }),
    ).rejects.toThrow("D1 credential write failed");
    expect(persistMetadata).not.toHaveBeenCalled();

    await expect(
      completePasskeyRegistration(
        registrationInput("root", registrationMetadata),
        {
          persistCredential: async () => "stored",
          persistMetadata: async () => {
            throw new Error("D1 metadata write failed");
          },
        },
      ),
    ).rejects.toThrow("D1 metadata write failed");
  });

  it("forwards a non-RFC AAGUID from real completion input without a second UUID rejection", async () => {
    const metadata = {
      ...registrationMetadata,
      aaguid: "d548826e-79b4-db40-a3d8-11116f7e8349",
    };
    const persistMetadata = vi.fn(async () => undefined);

    await expect(
      completePasskeyRegistration(registrationInput("root", metadata), {
        persistCredential: async () => "stored",
        persistMetadata,
      }),
    ).resolves.toBe("registered");
    expect(persistMetadata).toHaveBeenCalledWith(credential.id, metadata);
  });
});
