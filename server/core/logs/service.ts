import { and, desc, eq, isNull, lt, sql, type SQL } from "drizzle-orm";
import { db, schema } from "@server/db";
import { getLogRetentionDays } from "../settings/service";
import {
  logRetentionCutoff,
  type AccountFilter,
  type LogEntityFacet,
  type LogFacets,
  type LogItem,
  type LogList,
} from "./schema";

export async function recordLog(input: {
  consumerId: string;
  acmeAccountId: string;
  event: string;
  description: string;
}): Promise<void> {
  await db.insert(schema.consumerLogs).values({
    consumerId: input.consumerId,
    acmeAccountId: input.acmeAccountId,
    event: input.event,
    description: input.description,
  });
}

export async function pruneExpiredLogs(now = new Date()): Promise<void> {
  const retentionDays = await getLogRetentionDays();
  const cutoff = logRetentionCutoff(now, retentionDays);
  await db
    .delete(schema.consumerLogs)
    .where(lt(schema.consumerLogs.createdAt, cutoff));
}

interface LogFilter {
  consumerId?: string | null;
  account?: AccountFilter | null;
}

// 列表与 count 共用同一 predicate，筛选影响总数而不只是当前页。
function filterWhere({ consumerId, account }: LogFilter): SQL | undefined {
  const conditions: SQL[] = [];
  if (consumerId) {
    conditions.push(eq(schema.consumerLogs.consumerId, consumerId));
  }
  if (account) {
    if (account.kind === "unknown") {
      conditions.push(isNull(schema.consumerLogs.acmeAccountId));
    } else if (account.kind === "unbound") {
      conditions.push(eq(schema.consumerLogs.acmeAccountId, ""));
    } else {
      conditions.push(eq(schema.consumerLogs.acmeAccountId, account.id));
    }
  }
  if (conditions.length === 0) return undefined;
  return conditions.length === 1 ? conditions[0] : and(...conditions);
}

interface ListLogsInput extends LogFilter {
  page: number;
  limit: number;
}

export async function listLogs({
  page,
  limit,
  consumerId,
  account,
}: ListLogsInput): Promise<LogList> {
  const offset = (page - 1) * limit;
  const where = filterWhere({ consumerId, account });

  const [countRows, rows, facets] = await Promise.all([
    db
      .select({ count: sql<number>`count(*)` })
      .from(schema.consumerLogs)
      .where(where),
    db
      .select({
        id: schema.consumerLogs.id,
        consumerId: schema.consumerLogs.consumerId,
        consumerName: schema.consumers.name,
        acmeAccountId: schema.consumerLogs.acmeAccountId,
        acmeAccountName: schema.acmeAccounts.name,
        event: schema.consumerLogs.event,
        description: schema.consumerLogs.description,
        createdAt: schema.consumerLogs.createdAt,
      })
      .from(schema.consumerLogs)
      .leftJoin(
        schema.consumers,
        eq(schema.consumerLogs.consumerId, schema.consumers.id),
      )
      .leftJoin(
        schema.acmeAccounts,
        eq(schema.consumerLogs.acmeAccountId, schema.acmeAccounts.id),
      )
      .where(where)
      .orderBy(desc(schema.consumerLogs.id))
      .limit(limit)
      .offset(offset),
    loadLogFacets(),
  ]);

  const total = countRows[0]?.count ?? 0;

  const items: LogItem[] = rows.map((row) => ({
    id: row.id,
    consumerId: row.consumerId,
    consumerName: row.consumerName ?? null,
    acmeAccountId: row.acmeAccountId ?? null,
    acmeAccountName: row.acmeAccountName ?? null,
    event: row.event,
    description: row.description,
    createdAt: row.createdAt,
  }));

  return { items, total, facets };
}

// 筛选项来自日志里实际出现过的关联 ID，而不是当前实体表或当前筛选结果：
// 已删除实体仍可按 ID 筛选，筛选结果为空时选项依然可用。
async function loadLogFacets(): Promise<LogFacets> {
  const [consumerRows, accountRows] = await Promise.all([
    db
      .selectDistinct({
        id: schema.consumerLogs.consumerId,
        name: schema.consumers.name,
      })
      .from(schema.consumerLogs)
      .leftJoin(
        schema.consumers,
        eq(schema.consumerLogs.consumerId, schema.consumers.id),
      ),
    db
      .selectDistinct({
        id: schema.consumerLogs.acmeAccountId,
        name: schema.acmeAccounts.name,
      })
      .from(schema.consumerLogs)
      .leftJoin(
        schema.acmeAccounts,
        eq(schema.consumerLogs.acmeAccountId, schema.acmeAccounts.id),
      ),
  ]);

  const consumers: LogEntityFacet[] = consumerRows
    .filter((row) => row.id !== "")
    .map((row) => ({ id: row.id, name: row.name ?? null }));

  const acmeAccounts: LogEntityFacet[] = [];
  let hasUnknownAccount = false;
  let hasUnboundAccount = false;
  for (const row of accountRows) {
    if (row.id === null) {
      hasUnknownAccount = true;
    } else if (row.id === "") {
      hasUnboundAccount = true;
    } else {
      acmeAccounts.push({ id: row.id, name: row.name ?? null });
    }
  }

  return { consumers, acmeAccounts, hasUnknownAccount, hasUnboundAccount };
}
