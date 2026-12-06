import { Hono, type Context } from "hono";
import { HttpErr } from "@geektr.cloud/acrux-server";
import { authPublicOrigin, getAuthSession } from "./session";
import { passkeyRoutes } from "./passkey";
import { pubkeyRoutes } from "./pubkey";

/** 带 Origin 时要求与公开 origin（未配置则当前请求 origin）严格同源。 */
const hasSameOrigin = (c: Context): boolean => {
  const origin = c.req.header("origin");
  if (!origin) return true;
  try {
    return (
      new URL(origin).origin === (authPublicOrigin ?? new URL(c.req.url).origin)
    );
  } catch {
    return false;
  }
};

/** 仅注册 Passkey 登录、PGP bootstrap 与 session 状态端点。 */
export const authRoutes = new Hono()
  .post("/logout", async (c) => {
    if (!hasSameOrigin(c)) throw HttpErr(403, "forbidden");
    const session = await getAuthSession();
    session.clear(c);
    return c.json({ ok: true });
  })
  .get("/me", async (c) => {
    const session = await getAuthSession();
    const identity = await session.get(c);
    return c.json({ authenticated: Boolean(identity) });
  })
  .route("/passkey", passkeyRoutes)
  .route("/pubkey", pubkeyRoutes);
