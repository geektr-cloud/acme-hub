import { env } from "cloudflare:workers";
import { Hono } from "hono";
import {
  createPasskeyCredentialStore,
  createPasskeyRoutes,
  type PasskeyCredentialStore,
} from "@geektr.cloud/acrux-auth/server";
import {
  allowsAnonymousRegistration,
  type PasskeyConfiguration,
} from "./passkey-credential";
import { readPasskeyConfiguration } from "./passkey-storage";
import { forwardAuthRequest } from "./forward";
import { authPublicOrigin, getAuthSecret, getAuthSession } from "./session";

export const PASSKEY_MOUNT_PATH = "/api/auth/passkey";

interface PasskeyRuntime {
  configuration: PasskeyConfiguration;
  store: PasskeyCredentialStore;
}

const emptyRuntime = (configuration: PasskeyConfiguration): PasskeyRuntime => ({
  configuration,
  // 未配置或损坏时使用空 store；登录端点因此稳定返回 503。
  store: createPasskeyCredentialStore(),
});

/**
 * D1 是持久权威。每次请求重读并构造独立同步内存 store，新增、删除与其他
 * isolate 的写入立即生效；损坏配置仍 configured，但登录 503、匿名注册关闭。
 */
export const getPasskeyRuntime = async (): Promise<PasskeyRuntime> => {
  const configuration = await readPasskeyConfiguration();
  if (!configuration.configured || !configuration.credentials) {
    return emptyRuntime(configuration);
  }

  try {
    return {
      configuration,
      store: createPasskeyCredentialStore(...configuration.credentials),
    };
  } catch {
    return emptyRuntime({ configured: true, credentials: null });
  }
};

/**
 * 每请求构造协议路由，以便使用最新 D1 快照与匿名门禁。已有 session 时
 * `createPasskeyRoutes` 自身允许 attestation；匿名仍只在完全未配置时开放。
 */
export const passkeyRoutes = new Hono().all("/*", async (c) => {
  const runtime = await getPasskeyRuntime();
  if (
    c.req.method === "GET" &&
    new URL(c.req.url).pathname === `${PASSKEY_MOUNT_PATH}/status`
  ) {
    return c.json({ enabled: runtime.configuration.configured });
  }

  const [session, secret] = await Promise.all([
    getAuthSession(),
    getAuthSecret(),
  ]);
  const routes = createPasskeyRoutes({
    rpName: "acme-hub",
    username: "root",
    userDisplayName: "root",
    session,
    secret,
    publicOrigin: authPublicOrigin,
    store: runtime.store,
    allowAnonymousRegistration:
      Boolean(env.INITIAL_PUBLIC_KEY) &&
      allowsAnonymousRegistration(runtime.configuration),
  });

  return forwardAuthRequest(c, PASSKEY_MOUNT_PATH, routes);
});
