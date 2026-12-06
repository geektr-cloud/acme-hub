import { createMiddleware } from "hono/factory";
import { eq } from "drizzle-orm";
import { HttpErr } from "@geektr.cloud/acrux-server";
import { db, schema } from "@server/db";
import type { Consumer } from "@server/db/schema";
import { isSourceAllowed } from "@server/core/consumers/cidr";

export type PkiEnv = {
  Variables: { consumer: Consumer };
  Bindings: Cloudflare.Env;
};

export const requireConsumer = createMiddleware<PkiEnv>(async (c, next) => {
  const header = c.req.header("Authorization");
  if (!header?.startsWith("Bearer ")) throw HttpErr(401, "unauthorized");
  const token = header.slice(7).trim();
  if (!token) throw HttpErr(401, "unauthorized");

  const [row] = await db
    .select()
    .from(schema.consumers)
    .where(eq(schema.consumers.token, token))
    .limit(1);
  if (!row) throw HttpErr(401, "unauthorized");

  // 只信任 Cloudflare 边缘写入的 CF-Connecting-IP，不解析可伪造的 X-Forwarded-For。
  const sourceIp = c.req.header("CF-Connecting-IP");
  if (!isSourceAllowed(row.allowCidrs, sourceIp)) {
    throw HttpErr(403, "source address not allowed");
  }

  c.set("consumer", row);
  return next();
});
