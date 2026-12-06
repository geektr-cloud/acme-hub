import {
  createPasskeyCredentialStore,
  type PasskeyCredentialConfig,
  type PubKeyPasskeyCompletionInput,
  type PubKeyPasskeyCompletionResult,
} from "@geektr.cloud/acrux-auth/server";

export const PASSKEY_SETTING_KEY = "passkey_credential";
export const PASSKEY_SETTING_PREFIX = `${PASSKEY_SETTING_KEY}:`;

export const passkeyCredentialSettingKey = (id: string): string =>
  `${PASSKEY_SETTING_PREFIX}${id}`;

export interface StoredPasskeyCredentialRow {
  key: string;
  value: string;
  createdAt: string;
}

export interface StoredPasskeyCredential extends PasskeyCredentialConfig {
  createdAt: string;
  settingKeys: string[];
}

/**
 * `configured:false` 与“损坏”必须可区分：前者允许匿名 PGP bootstrap，
 * 后者必须 fail closed，不能重新开放匿名注册。
 */
export type PasskeyConfiguration =
  | { configured: false; credentials: [] }
  | { configured: true; credentials: StoredPasskeyCredential[] | null };

export type PasskeyRegistrationDecision =
  "insert" | "idempotent" | "conflict" | "corrupt";

const corruptedConfiguration = (): PasskeyConfiguration => ({
  configured: true,
  credentials: null,
});

const isRecord = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

/** 校验 wire 形状、canonical base64url 与 COSE public key。 */
export const parseWirePasskeyCredential = (
  value: unknown,
): PasskeyCredentialConfig | undefined => {
  if (!isRecord(value)) return undefined;
  if (
    typeof value.id !== "string" ||
    typeof value.public_key !== "string" ||
    Object.keys(value).length !== 2
  ) {
    return undefined;
  }

  const credential = { id: value.id, publicKey: value.public_key };
  try {
    createPasskeyCredentialStore(credential);
    return credential;
  } catch {
    return undefined;
  }
};

export interface PasskeyRegistrationPersistence {
  persistCredential: (
    credential: PasskeyCredentialConfig,
  ) => Promise<"stored" | "conflict" | "corrupt">;
  persistMetadata: (
    id: string,
    metadata: NonNullable<PubKeyPasskeyCompletionInput["metadata"]>,
  ) => Promise<void>;
}

/**
 * 包已完成 proof、PGP 与凭据边界校验。这里只执行 acme-hub 的 root 门禁和
 * D1 完成顺序；持久化异常继续抛出，由包统一映射为 500。
 */
export const completePasskeyRegistration = async (
  { credential, metadata, proof }: PubKeyPasskeyCompletionInput,
  persistence: PasskeyRegistrationPersistence,
): Promise<PubKeyPasskeyCompletionResult> => {
  // 受信 PGP 签名只证明消息来源；acme-hub 还要求 legacy proof username 固定为 root。
  if (!("username" in proof) || proof.username !== "root") return "forbidden";

  const persisted = await persistence.persistCredential(credential);
  if (persisted === "conflict") return "conflict";
  if (persisted === "corrupt") {
    throw new Error("Passkey credential storage is corrupt");
  }

  if (metadata) {
    // 先确认凭据已落库，再写独立 sidecar；失败可凭同一 proof 幂等重试补齐。
    await persistence.persistMetadata(credential.id, metadata);
  }
  return "registered";
};

/**
 * 合并 legacy 与 `passkey_credential:<id>` 行。任何坏行、key/id 不匹配或
 * 同 id 不同公钥都会污染整个配置；同 id 同公钥只去重，不掩盖其他坏行。
 */
export const parseStoredPasskeyCredentials = (
  rows: StoredPasskeyCredentialRow[],
): PasskeyConfiguration => {
  if (rows.length === 0) return { configured: false, credentials: [] };

  const credentials = new Map<string, StoredPasskeyCredential>();
  for (const row of rows) {
    let credential: PasskeyCredentialConfig | undefined;
    try {
      credential = parseWirePasskeyCredential(JSON.parse(row.value));
    } catch {
      return corruptedConfiguration();
    }
    if (!credential) return corruptedConfiguration();
    if (
      row.key !== PASSKEY_SETTING_KEY &&
      row.key !== passkeyCredentialSettingKey(credential.id)
    ) {
      return corruptedConfiguration();
    }

    const existing = credentials.get(credential.id);
    if (existing) {
      if (existing.publicKey !== credential.publicKey) {
        return corruptedConfiguration();
      }
      existing.settingKeys.push(row.key);
      if (row.createdAt < existing.createdAt) {
        existing.createdAt = row.createdAt;
      }
      continue;
    }

    credentials.set(credential.id, {
      ...credential,
      createdAt: row.createdAt,
      settingKeys: [row.key],
    });
  }

  return {
    configured: true,
    credentials: [...credentials.values()]
      .map((credential) => ({
        ...credential,
        settingKeys: [...credential.settingKeys].sort(),
      }))
      .sort(
        (a, b) =>
          a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id),
      ),
  };
};

export const serializePasskeyCredential = (
  credential: PasskeyCredentialConfig,
): string =>
  JSON.stringify({ id: credential.id, public_key: credential.publicKey });

export const allowsAnonymousRegistration = (
  configuration: PasskeyConfiguration,
): boolean => !configuration.configured;

/**
 * 新凭据始终写自己的 prefix key。已有其他 id 不阻止新增；同 id 同公钥幂等，
 * 同 id 异公钥冲突，任何损坏存储都拒绝写入。
 */
export const decidePasskeyRegistration = (
  configuration: PasskeyConfiguration,
  candidate: PasskeyCredentialConfig,
): PasskeyRegistrationDecision => {
  if (!configuration.configured) return "insert";
  if (!configuration.credentials) return "corrupt";

  const existing = configuration.credentials.find(
    (credential) => credential.id === candidate.id,
  );
  if (!existing) return "insert";
  return existing.publicKey === candidate.publicKey ? "idempotent" : "conflict";
};
