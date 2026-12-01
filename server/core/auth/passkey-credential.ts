import {
  createPasskeyCredentialStore,
  type PasskeyCredentialConfig,
} from "@acrux/auth/server";
import {
  passkeyRegistrationMetadataSchema,
  type PasskeyRegistrationMetadata,
} from "./passkey-metadata";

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

export interface PasskeyRegistration {
  credential: PasskeyCredentialConfig;
  metadata?: PasskeyRegistrationMetadata;
}

/**
 * PGP 路由已验签并返回 200；此函数只从克隆请求中提取同一凭据与展示元数据。
 * metadata 不进入 proof、公钥或认证配置；旧客户端不提供时保持缺省。
 */
export const parseRegistration = (
  body: unknown,
): PasskeyRegistration | undefined => {
  if (!isRecord(body)) return undefined;
  const credential = parseWirePasskeyCredential(body.credential);
  if (!credential) return undefined;
  if (body.metadata === undefined) return { credential };

  const metadata = passkeyRegistrationMetadataSchema.safeParse(body.metadata);
  return metadata.success ? { credential, metadata: metadata.data } : undefined;
};

export const parseRegistrationCredential = (
  body: unknown,
): PasskeyCredentialConfig | undefined => parseRegistration(body)?.credential;

/**
 * 仅在 inner `createPubKeyPasskeyRoutes` 返回 200 后调用：包已完成完整 proof、
 * 时间窗、凭据绑定与 PGP 验签。这里只用已验 credential 后缀反推 username，
 * 做 acme-hub 的固定 `root` 授权比对，不能替代包解析。
 */
export const isRootRegistration = (
  body: unknown,
  credential: PasskeyCredentialConfig,
): boolean => {
  if (!isRecord(body) || typeof body.message !== "string") return false;
  const separator = body.message.indexOf(":");
  if (separator <= 0) return false;

  const remainder = body.message.slice(separator + 1);
  const suffix = `:${credential.id}:${credential.publicKey}`;
  if (!remainder.endsWith(suffix)) return false;
  return remainder.slice(0, remainder.length - suffix.length) === "root";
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
