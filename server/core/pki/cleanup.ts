import { sql } from "drizzle-orm";
import { v7 as uuidv7 } from "uuid";
import { db, schema } from "@server/db";
import { acquire, release } from "../resource-locks/service";
import { getCertificateReclaimWaitDays } from "../settings/service";
import { ISSUE_TTL_MS } from "./core";
import { lockIdOf } from "./hash";
import { cleanupLockTargets } from "./cleanup-policy";
import { certificateReclaimCutoff } from "./reclaim";

export const MAX_CLEANUP_PER_RUN = 50;

/**
 * 闲置证书清理：按 `COALESCE(lastFetchedAt, createdAt)` 从最久未使用开始，
 * 硬删除超过回收等待期限的本地 Certificate 行（含私钥与失败占位行）。
 *
 * 每张证书获取与签发/续期相同的域名锁，拿不到则跳过；删除 SQL 再次核对
 * id 与闲置截止点，避免选中后发生获取仍被误删。逐张失败隔离，余量下轮结转。
 */
export async function cleanupIdleCertificates(now = new Date()): Promise<void> {
  const waitDays = await getCertificateReclaimWaitDays();
  const cutoff = certificateReclaimCutoff(now, waitDays);

  const candidates = await db
    .select({
      id: schema.certificates.id,
      sans: schema.certificates.sans,
    })
    .from(schema.certificates)
    .where(
      sql`COALESCE(${schema.certificates.lastFetchedAt}, ${schema.certificates.createdAt}) < ${cutoff}`,
    )
    .orderBy(
      sql`COALESCE(${schema.certificates.lastFetchedAt}, ${schema.certificates.createdAt}) ASC`,
    )
    .limit(MAX_CLEANUP_PER_RUN);

  let deleted = 0;
  let skipped = 0;
  let failed = 0;

  for (const cert of candidates) {
    const lockOwner = uuidv7();
    const lockIds = await Promise.all(
      cleanupLockTargets(cert.sans as string[] | null).map((domain) =>
        lockIdOf(domain),
      ),
    );
    let locked = false;

    try {
      // 没有可加锁的域名就没有并发保护：宁可不删，也不能无锁删除。
      if (lockIds.length === 0) {
        skipped++;
        continue;
      }

      locked = await acquire(
        lockIds,
        lockOwner,
        `cleanup:${cert.id}`,
        ISSUE_TTL_MS,
      );
      if (!locked) {
        skipped++;
        continue;
      }

      const result = await db.run(sql`
        DELETE FROM "Certificate"
        WHERE "id" = ${cert.id}
          AND COALESCE("lastFetchedAt", "createdAt") < ${cutoff}
      `);
      if (result.meta.changes > 0) {
        deleted++;
      } else {
        skipped++;
      }
    } catch (err) {
      failed++;
      const message = err instanceof Error ? err.message : String(err);
      console.error(
        `[cron] Failed to clean up idle certificate ${cert.id}: ${message}`,
      );
    } finally {
      if (locked) {
        await release(lockOwner);
      }
    }
  }

  console.log(
    `[cron] Idle cleanup complete: ${deleted} deleted, ${skipped} skipped, ${failed} failed`,
  );
}
