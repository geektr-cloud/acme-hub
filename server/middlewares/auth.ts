import { createMiddleware } from "hono/factory";
import { HttpErr } from "@geektr.cloud/acrux-server";
import { getAuthSession } from "@server/core/auth/session";

/**
 * 所有 `/api/*` 均需有效 session（含 GET），唯一例外是登录流程 `/api/auth/*`。
 * `/pki/v1` 不在 `/api` 下，自带 Bearer 鉴权，不经过这里。
 */
export const requireAuth = createMiddleware(async (c, next) => {
  if (c.req.path.startsWith("/api/auth/")) return next();

  const session = await getAuthSession();
  const identity = await session.get(c);
  if (!identity) throw HttpErr(401, "unauthorized");
  c.set("authIdentity", identity);
  return next();
});
