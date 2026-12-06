import { sql } from "drizzle-orm";
import { HttpErr } from "@geektr.cloud/acrux-server";
import { db } from "@server/db";

export type FetchMarkOutcome = "written" | "throttled" | "missing";

/**
 * 推进证书 `lastFetchedAt`。
 *
 * - 条件与写入值都取数据库当前时间，避免请求内存里可能过期的副本。
 * - 只有 `NULL` 或距上次获取严格超过 24 小时才写；否则视为节流成功（不写库）。
 * - 用裸 SQL 绕过 drizzle `$onUpdate`，保证 `updatedAt` 不被改写。
 * - 0 行变更后再查存在性，区分「节流」与「行已被删除」。
 */
export async function markCertificateFetched(
  certificateId: string,
): Promise<FetchMarkOutcome> {
  const result = await db.run(sql`
    UPDATE "Certificate"
    SET "lastFetchedAt" = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
    WHERE "id" = ${certificateId}
      AND (
        "lastFetchedAt" IS NULL
        OR "lastFetchedAt" < strftime('%Y-%m-%dT%H:%M:%fZ', 'now', '-1 day')
      )
  `);

  if (result.meta.changes > 0) return "written";

  const existing = await db.get<{ id: string }>(sql`
    SELECT "id" FROM "Certificate" WHERE "id" = ${certificateId} LIMIT 1
  `);
  return existing ? "throttled" : "missing";
}

/**
 * 在提交成功响应（JSON 或 SSE `completed`）前确认获取活动。
 * 记录已删除或写入失败时抛错，调用方因此不能报告成功。
 */
export async function confirmCertificateFetched(
  certificateId: string,
): Promise<void> {
  const outcome = await markCertificateFetched(certificateId);
  if (outcome === "missing") {
    throw HttpErr(503, "certificate is no longer available");
  }
}
