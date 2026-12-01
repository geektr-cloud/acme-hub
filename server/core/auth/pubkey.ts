import { env } from "cloudflare:workers";
import { Hono, type Context } from "hono";
import {
  createPasskeyCredentialStore,
  createPubKeyPasskeyRoutes,
  createPubKeyResolver,
  type PubKeyResolver,
} from "@acrux/auth/server";
import {
  allowsAnonymousRegistration,
  isRootRegistration,
  parseRegistration,
} from "./passkey-credential";
import {
  persistPasskeyCredential,
  persistPasskeyCredentialMetadata,
} from "./passkey-storage";
import { forwardAuthRequest } from "./forward";
import { createRetainedSingleflight } from "./singleflight";
import { getPasskeyRuntime } from "./passkey";
import { authPublicOrigin, getAuthSession } from "./session";

const PUBKEY_MOUNT_PATH = "/api/auth/pubkey";

/**
 * Workers 禁止 module global fetch：只创建 resolver，首请求在请求上下文启动。
 */
export const pubkeyResolver: PubKeyResolver | undefined = env.INITIAL_PUBLIC_KEY
  ? createPubKeyResolver(env.INITIAL_PUBLIC_KEY, { autoStart: false })
  : undefined;

const startPubkeyResolver = pubkeyResolver
  ? createRetainedSingleflight(() => {
      // ensureStarted 先创建在途任务，紧随其后的 refresh 复用同一个 Promise。
      pubkeyResolver.ensureStarted();
      return pubkeyResolver.refresh();
    })
  : undefined;

const startResolver = (c: Context) => {
  const pending = startPubkeyResolver?.();
  if (!pending) return undefined;
  // 首次 fetch 绑定请求生命周期；GET /keys 还会显式等待它。
  c.executionCtx.waitUntil(pending.catch(() => undefined));
  return pending;
};

const disabled = (c: Context) => c.json({ error: "Not Found" }, 404);
const unauthorized = (c: Context) => c.json({ error: "Unauthorized" }, 401);
const internalError = (c: Context) =>
  c.json({ error: "Internal Server Error" }, 500);

/**
 * 无凭据时保持匿名 PGP bootstrap；已有或损坏凭据时 `/keys`、`/refresh` 与
 * `/register` 都要求有效 session。注册仍须通过包内 proof 与 PGP 验签，再由
 * acme-hub insert-only 持久化；成功不写 session，也不激活全局内存状态。
 */
export const pubkeyRoutes = new Hono().all("/*", async (c) => {
  const runtime = await getPasskeyRuntime();
  if (!pubkeyResolver) return disabled(c);

  if (!allowsAnonymousRegistration(runtime.configuration)) {
    const session = await getAuthSession();
    if (!(await session.get(c))) return unauthorized(c);
  }

  const pathname = new URL(c.req.url).pathname;
  const isKeys =
    c.req.method === "GET" && pathname === `${PUBKEY_MOUNT_PATH}/keys`;
  const starting = startResolver(c);
  if (isKeys && starting) {
    try {
      // 首次响应必须等到 ready/error，不能再把初始 loading 透传给前端。
      await starting;
    } catch {
      // 转发后由协议层返回 error 快照；Promise 引用已清除，下一 GET 可重试。
    }
  }

  const isRegister =
    c.req.method === "POST" && pathname === `${PUBKEY_MOUNT_PATH}/register`;
  // 在 inner app 消费原始 body 前克隆；200 后只能持久化同一份已验签凭据。
  const registrationRequest = isRegister ? c.req.raw.clone() : undefined;
  const stagingStore = createPasskeyCredentialStore();
  const routes = createPubKeyPasskeyRoutes({
    resolver: pubkeyResolver,
    store: stagingStore,
    publicOrigin: authPublicOrigin,
  });
  const response = await forwardAuthRequest(c, PUBKEY_MOUNT_PATH, routes);

  if (!isRegister || response.status !== 200 || !registrationRequest) {
    return response;
  }

  let body: unknown;
  try {
    body = await registrationRequest.json();
  } catch {
    return internalError(c);
  }
  const registration = parseRegistration(body);
  if (!registration) return internalError(c);
  const { credential, metadata } = registration;
  // 受信 PGP 签名只证明消息来源；acme-hub 还要求 proof username 固定为 root。
  if (!isRootRegistration(body, credential)) {
    return c.json({ error: "Forbidden" }, 403);
  }

  let persisted: Awaited<ReturnType<typeof persistPasskeyCredential>>;
  try {
    persisted = await persistPasskeyCredential(credential);
  } catch {
    // D1 未确认写入时不伪造成功；客户端可保留同一 proof 重试。
    return internalError(c);
  }
  if (persisted === "conflict") return c.json({ error: "Conflict" }, 409);
  if (persisted === "corrupt") return internalError(c);

  if (metadata) {
    try {
      // 先确认凭据已落库，再写独立 sidecar；失败可凭同一 proof 幂等重试补齐。
      await persistPasskeyCredentialMetadata(credential.id, metadata);
    } catch {
      return internalError(c);
    }
  }

  return response;
});
