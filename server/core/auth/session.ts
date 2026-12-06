import { env } from "cloudflare:workers";
import { eq } from "drizzle-orm";
import {
  createAuthSession,
  type AuthSession,
} from "@geektr.cloud/acrux-auth/server";
import { db, schema } from "@server/db";

const AUTH_SESSION_SECRET_KEY = "auth_session_secret";

const randomSecret = (): string =>
  Array.from(crypto.getRandomValues(new Uint8Array(32)), (byte) =>
    byte.toString(16).padStart(2, "0"),
  ).join("");

/**
 * 首个请求生成随机 32 字节密钥并 insert-only；并发请求随后都 select 同一权威值。
 * 不依赖 env，也不经过公开 settings API。两语句无需 batch：后写者会读到赢家。
 */
const resolveAuthSecret = async (): Promise<string> => {
  await db
    .insert(schema.settings)
    .values({ key: AUTH_SESSION_SECRET_KEY, value: randomSecret() })
    .onConflictDoNothing();

  const [row] = await db
    .select({ value: schema.settings.value })
    .from(schema.settings)
    .where(eq(schema.settings.key, AUTH_SESSION_SECRET_KEY))
    .limit(1);
  if (!row?.value) throw new Error("Auth session secret is unavailable");
  return row.value;
};

let authSecretPromise: Promise<string> | undefined;
let authSessionPromise: Promise<AuthSession> | undefined;

/** per-isolate 缓存；失败必须清缓存，让后续请求可以重试 D1。 */
export const getAuthSecret = (): Promise<string> => {
  if (!authSecretPromise) {
    const pending = resolveAuthSecret();
    authSecretPromise = pending;
    void pending.catch(() => {
      if (authSecretPromise === pending) authSecretPromise = undefined;
    });
  }
  return authSecretPromise;
};

export const getAuthSession = (): Promise<AuthSession> => {
  if (!authSessionPromise) {
    const pending = getAuthSecret().then((secret) =>
      createAuthSession({ secret }),
    );
    authSessionPromise = pending;
    void pending.catch(() => {
      if (authSessionPromise === pending) authSessionPromise = undefined;
    });
  }
  return authSessionPromise;
};

/** 显式公开 origin；生产必须配置，本地缺失时由协议层回退请求 origin。 */
const configuredPublicOrigin = env.PUBLIC_ORIGIN || undefined;

/** 规范化为 `URL.origin`（尾斜杠、默认端口归一）。 */
export const authPublicOrigin = configuredPublicOrigin
  ? new URL(configuredPublicOrigin).origin
  : undefined;
