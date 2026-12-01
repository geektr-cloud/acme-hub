import { eq, and, inArray, lt } from "drizzle-orm";
import { db, schema } from "@server/db";
import { ownsEveryLock } from "./ownership";

/**
 * 获取一组资源锁。只有全部 id 都由 `owner` 持有时返回 true。
 *
 * 并发安全的所有权算法（D1 无跨语句事务，用「写不覆盖 + 回读校验」保证）：
 *
 * 1. 先删除本组 id 中已过期的锁。
 * 2. 逐条 `onConflictDoNothing` 插入：绝不覆盖其他 owner 已持有的锁或到期时间。
 * 3. 只 `UPDATE ... WHERE id IN ids AND owner = owner` 刷新本 owner 的到期时间
 *    与 remark，保留同 owner 重入语义。
 * 4. 回读全部 id，要求每个 id 都存在且 owner 匹配；否则释放本次新插入的
 *    部分锁（只删本 owner 的行）并返回 false。
 *
 * 步骤交错时可能两个 owner 都失败（各自回滚自己插到的部分锁），但不会
 * 两个都成功。空 id 列表表示无需加锁，直接成功。
 */
export async function acquire(
  ids: string[],
  owner: string,
  remark: string,
  ttlMs = 10 * 60_000,
): Promise<boolean> {
  if (ids.length === 0) return true;

  const now = new Date();
  const expiresAt = new Date(now.getTime() + ttlMs).toISOString();
  const nowStr = now.toISOString();

  await db
    .delete(schema.resourceLocks)
    .where(
      and(
        inArray(schema.resourceLocks.id, ids),
        lt(schema.resourceLocks.expiresAt, nowStr),
      ),
    );

  const inserted: string[] = [];
  for (const id of ids) {
    const rows = await db
      .insert(schema.resourceLocks)
      .values({ id, owner, remark, expiresAt })
      .onConflictDoNothing()
      .returning({ id: schema.resourceLocks.id });
    for (const row of rows) inserted.push(row.id);
  }

  await db
    .update(schema.resourceLocks)
    .set({ expiresAt, remark })
    .where(
      and(
        inArray(schema.resourceLocks.id, ids),
        eq(schema.resourceLocks.owner, owner),
      ),
    );

  const rows = await db
    .select({ id: schema.resourceLocks.id, owner: schema.resourceLocks.owner })
    .from(schema.resourceLocks)
    .where(inArray(schema.resourceLocks.id, ids));

  if (!ownsEveryLock(ids, rows, owner)) {
    if (inserted.length > 0) await releaseIds(inserted, owner);
    return false;
  }

  return true;
}

export async function release(owner: string): Promise<void> {
  await db
    .delete(schema.resourceLocks)
    .where(eq(schema.resourceLocks.owner, owner));
}

export async function releaseIds(ids: string[], owner: string): Promise<void> {
  await db
    .delete(schema.resourceLocks)
    .where(
      and(
        inArray(schema.resourceLocks.id, ids),
        eq(schema.resourceLocks.owner, owner),
      ),
    );
}

export async function renew(owner: string, ttlMs = 10 * 60_000): Promise<void> {
  const expiresAt = new Date(Date.now() + ttlMs).toISOString();
  await db
    .update(schema.resourceLocks)
    .set({ expiresAt })
    .where(eq(schema.resourceLocks.owner, owner));
}
