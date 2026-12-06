import { eq, inArray, or, sql } from "drizzle-orm";
import type { PasskeyCredentialConfig } from "@geektr.cloud/acrux-auth/server";
import { db, schema } from "@server/db";
import {
  decidePasskeyRegistration,
  parseStoredPasskeyCredentials,
  passkeyCredentialSettingKey,
  PASSKEY_SETTING_KEY,
  PASSKEY_SETTING_PREFIX,
  serializePasskeyCredential,
  type PasskeyConfiguration,
} from "./passkey-credential";
import {
  emptyPasskeyCredentialMetadata,
  parsePasskeyCredentialMetadata,
  passkeyMetadataSettingKey,
  renamePasskeyCredentialMetadata,
  serializePasskeyCredentialMetadata,
  type PasskeyCredentialMetadata,
  type PasskeyRegistrationMetadata,
} from "./passkey-metadata";

/** legacy 或精确 prefix；substr 避免 LIKE 下划线通配。 */
export const readPasskeyConfiguration =
  async (): Promise<PasskeyConfiguration> => {
    const rows = await db
      .select({
        key: schema.settings.key,
        value: schema.settings.value,
        createdAt: schema.settings.createdAt,
      })
      .from(schema.settings)
      .where(
        or(
          eq(schema.settings.key, PASSKEY_SETTING_KEY),
          sql`substr(${schema.settings.key}, 1, ${PASSKEY_SETTING_PREFIX.length}) = ${PASSKEY_SETTING_PREFIX}`,
        ),
      );
    return parseStoredPasskeyCredentials(rows);
  };

export type PersistPasskeyCredentialResult = "stored" | "conflict" | "corrupt";

/**
 * D1 是唯一权威。初读只提前拒绝冲突/损坏；insert 与幂等结果都必须对候选
 * 自己的 key 执行 insert-only，最后重读确认并发删除后仍能取回候选凭据。
 */
export const persistPasskeyCredential = async (
  credential: PasskeyCredentialConfig,
): Promise<PersistPasskeyCredentialResult> => {
  const initialDecision = decidePasskeyRegistration(
    await readPasskeyConfiguration(),
    credential,
  );
  if (initialDecision === "corrupt" || initialDecision === "conflict") {
    return initialDecision;
  }

  await db
    .insert(schema.settings)
    .values({
      key: passkeyCredentialSettingKey(credential.id),
      value: serializePasskeyCredential(credential),
    })
    .onConflictDoNothing();

  const finalDecision = decidePasskeyRegistration(
    await readPasskeyConfiguration(),
    credential,
  );
  if (finalDecision === "idempotent") return "stored";
  if (finalDecision === "insert") {
    throw new Error("Passkey credential insert did not persist");
  }
  return finalDecision;
};

const readPasskeyMetadataRow = async (id: string) => {
  const [row] = await db
    .select({ value: schema.settings.value })
    .from(schema.settings)
    .where(eq(schema.settings.key, passkeyMetadataSettingKey(id)))
    .limit(1);
  return row;
};

const writePasskeyMetadata = async (
  id: string,
  value: PasskeyCredentialMetadata,
): Promise<void> => {
  const serialized = serializePasskeyCredentialMetadata(value);
  await db
    .insert(schema.settings)
    .values({ key: passkeyMetadataSettingKey(id), value: serialized })
    .onConflictDoUpdate({
      target: schema.settings.key,
      set: { value: serialized },
    });
};

/** 注册确认后写 sidecar；重试保留已设置名称，并可补齐先前失败的写入。 */
export const persistPasskeyCredentialMetadata = async (
  id: string,
  metadata: PasskeyRegistrationMetadata,
): Promise<void> => {
  const row = await readPasskeyMetadataRow(id);
  const current = row
    ? (parsePasskeyCredentialMetadata(row.value) ??
      emptyPasskeyCredentialMetadata())
    : emptyPasskeyCredentialMetadata();
  await writePasskeyMetadata(id, { ...current, metadata });
};

/** 只读取当前凭据的 sidecar。坏行单独映射为缺省，不污染认证配置。 */
export const readPasskeyCredentialMetadata = async (
  ids: readonly string[],
): Promise<Map<string, PasskeyCredentialMetadata>> => {
  const result = new Map<string, PasskeyCredentialMetadata>();
  if (ids.length === 0) return result;

  const rows = await db
    .select({ key: schema.settings.key, value: schema.settings.value })
    .from(schema.settings)
    .where(
      inArray(
        schema.settings.key,
        ids.map((id) => passkeyMetadataSettingKey(id)),
      ),
    );
  for (const id of ids) {
    const key = passkeyMetadataSettingKey(id);
    const row = rows.find((candidate) => candidate.key === key);
    if (!row) continue;
    const parsed = parsePasskeyCredentialMetadata(row.value);
    if (parsed) result.set(id, parsed);
  }
  return result;
};

export type UpdatePasskeyCredentialNameResult =
  "updated" | "not_found" | "corrupt" | "metadata_corrupt";

export const updatePasskeyCredentialName = async (
  id: string,
  name: string | null,
): Promise<UpdatePasskeyCredentialNameResult> => {
  const configuration = await readPasskeyConfiguration();
  if (configuration.credentials === null) return "corrupt";
  if (!configuration.credentials.some((credential) => credential.id === id)) {
    return "not_found";
  }

  const row = await readPasskeyMetadataRow(id);
  const current = row ? parsePasskeyCredentialMetadata(row.value) : undefined;
  // 无法确认原 metadata 是否仍有效时拒绝覆盖，避免改名造成静默丢失。
  if (row && !current) return "metadata_corrupt";
  await writePasskeyMetadata(
    id,
    renamePasskeyCredentialMetadata(
      current ?? emptyPasskeyCredentialMetadata(),
      name,
    ),
  );
  return "updated";
};

export type DeletePasskeyCredentialResult = "deleted" | "not_found" | "corrupt";

/** 删除同一 id 的 prefix 与 legacy 行；不动 session，也不限制最后一把。 */
export const deletePasskeyCredential = async (
  id: string,
): Promise<DeletePasskeyCredentialResult> => {
  const configuration = await readPasskeyConfiguration();
  if (configuration.credentials === null) return "corrupt";

  const credential = configuration.credentials.find(
    (candidate) => candidate.id === id,
  );
  if (!credential) return "not_found";

  await db
    .delete(schema.settings)
    .where(
      inArray(schema.settings.key, [
        ...credential.settingKeys,
        passkeyMetadataSettingKey(id),
      ]),
    );
  return "deleted";
};
