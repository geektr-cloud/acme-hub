import { z } from "zod";
import type { PubKeyPasskeyRegisterRequest } from "@geektr.cloud/acrux-auth/server";

export type PasskeyRegistrationMetadata = NonNullable<
  PubKeyPasskeyRegisterRequest["metadata"]
>;

export const PASSKEY_METADATA_SETTING_PREFIX = "passkey_credential_meta:";

export const passkeyMetadataSettingKey = (id: string): string =>
  `${PASSKEY_METADATA_SETTING_PREFIX}${id}`;

/** 与上游 wire schema 对齐；sidecar 损坏时由独立解析器丢弃，不进入认证配置。 */
export const passkeyRegistrationMetadataSchema = z
  .strictObject({
    // AAGUID 是任意 128-bit 标识，不要求 RFC UUID version / variant。
    aaguid: z
      .string()
      .regex(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i),
    fmt: z.string().min(1).max(64),
    counter: z.uint32(),
    transports: z.array(z.string().min(1).max(64)).max(16).optional(),
    backup_eligible: z.boolean(),
    backed_up: z.boolean(),
    device_type: z.enum(["singleDevice", "multiDevice"]),
  })
  .superRefine((metadata, context) => {
    if (metadata.backup_eligible !== (metadata.device_type === "multiDevice")) {
      context.addIssue({
        code: "custom",
        path: ["backup_eligible"],
        message: "backup_eligible must match device_type",
      });
    }
    if (!metadata.backup_eligible && metadata.backed_up) {
      context.addIssue({
        code: "custom",
        path: ["backed_up"],
        message: "backed_up requires backup_eligible",
      });
    }
  }) satisfies z.ZodType<PasskeyRegistrationMetadata>;

const normalizedName = z
  .string()
  .min(1)
  .max(100)
  .refine((name) => name.trim() === name && !/[\p{Cc}]/u.test(name));

const sidecarSchema = z.strictObject({
  name: normalizedName.nullable(),
  metadata: passkeyRegistrationMetadataSchema.nullable(),
});

export interface PasskeyCredentialMetadata {
  name: string | null;
  metadata: PasskeyRegistrationMetadata | null;
}

export const emptyPasskeyCredentialMetadata =
  (): PasskeyCredentialMetadata => ({
    name: null,
    metadata: null,
  });

/**
 * `undefined` 表示损坏；合法旧名称或 metadata 都必须完整保留，不能只解析半行。
 */
export const parsePasskeyCredentialMetadata = (
  value: string,
): PasskeyCredentialMetadata | undefined => {
  try {
    const parsed = sidecarSchema.safeParse(JSON.parse(value));
    return parsed.success ? parsed.data : undefined;
  } catch {
    return undefined;
  }
};

export const serializePasskeyCredentialMetadata = (
  value: PasskeyCredentialMetadata,
): string => JSON.stringify(value);

/**
 * trim 后空串表示清除；非空名称最长 100 字符且不接受控制字符。
 * `undefined` 表示输入非法，`null` 表示清除。
 */
export const normalizePasskeyCredentialName = (
  value: string,
): string | null | undefined => {
  const name = value.trim();
  if (!name) return null;
  if (name.length > 100 || /[\p{Cc}]/u.test(name)) return undefined;
  return name;
};

export const renamePasskeyCredentialMetadata = (
  current: PasskeyCredentialMetadata,
  name: string | null,
): PasskeyCredentialMetadata => ({
  ...current,
  // 显式保留有效 metadata；改名不能把它静默重置为 null。
  metadata: current.metadata,
  name,
});
