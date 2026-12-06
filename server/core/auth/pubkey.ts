import { env } from "cloudflare:workers";
import { Hono, type Context } from "hono";
import {
  createPubKeyPasskeyRoutes,
  createPubKeyResolver,
  type PubKeyResolver,
} from "@geektr.cloud/acrux-auth/server";
import {
  allowsAnonymousRegistration,
  completePasskeyRegistration,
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

/**
 * 无凭据时保持匿名 PGP bootstrap；已有或损坏凭据时 `/keys`、`/refresh` 与
 * `/register` 都要求有效 session。注册仍须通过包内 proof 与 PGP 验签，再由
 * completion 执行 root 门禁与 D1 持久化；成功不写 session，也不激活全局内存状态。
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

  const routes = createPubKeyPasskeyRoutes({
    resolver: pubkeyResolver,
    completeRegistration: (input) =>
      completePasskeyRegistration(input, {
        persistCredential: persistPasskeyCredential,
        persistMetadata: persistPasskeyCredentialMetadata,
      }),
    publicOrigin: authPublicOrigin,
  });
  return forwardAuthRequest(c, PUBKEY_MOUNT_PATH, routes);
});
