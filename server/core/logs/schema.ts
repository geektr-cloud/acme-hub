import { z } from "zod";

export const logItem = z.object({
  id: z.string(),
  consumerId: z.string(),
  consumerName: z.string().nullable(),
  // 事件发生时 Consumer 绑定的 ACME 账户。null = 历史未知；空串 = 事件时未绑定。
  acmeAccountId: z.string().nullable(),
  // 关联账户的当前展示名。账户已删除时为 null；账户存在但未命名为空串。
  acmeAccountName: z.string().nullable(),
  event: z.string(),
  description: z.string(),
  createdAt: z.string(),
});

export type LogItem = z.infer<typeof logItem>;

export const logEntityFacet = z.object({
  id: z.string(),
  name: z.string().nullable(),
});

export type LogEntityFacet = z.infer<typeof logEntityFacet>;

export const logFacets = z.object({
  consumers: z.array(logEntityFacet),
  acmeAccounts: z.array(logEntityFacet),
  hasUnknownAccount: z.boolean(),
  hasUnboundAccount: z.boolean(),
});

export type LogFacets = z.infer<typeof logFacets>;

export const logList = z.object({
  items: z.array(logItem),
  total: z.number(),
  facets: logFacets,
});

export type LogList = z.infer<typeof logList>;

// ── filters ───────────────────────────────────────────────────────────────────

export const ACCOUNT_FILTER_UNKNOWN = "unknown";
export const ACCOUNT_FILTER_UNBOUND = "unbound";

export type AccountFilter =
  { kind: "unknown" } | { kind: "unbound" } | { kind: "id"; id: string };

/**
 * 解析 ACME 账户筛选参数。空值表示不过滤；`unknown` / `unbound` 是显式状态哨兵，
 * 其余值按账户 ID 处理（UUID 不会与这两个哨兵冲突）。
 */
export function parseAccountFilter(
  raw: string | null | undefined,
): AccountFilter | null {
  const value = raw?.trim();
  if (!value) return null;
  if (value === ACCOUNT_FILTER_UNKNOWN) return { kind: "unknown" };
  if (value === ACCOUNT_FILTER_UNBOUND) return { kind: "unbound" };
  return { kind: "id", id: value };
}

// ── display helpers ───────────────────────────────────────────────────────────

export type EntityDisplayState = "resolved" | "unnamed" | "deleted";

/** 名称缺失（null）= 实体已删除；空串 = 实体存在但未命名。 */
export function entityDisplayState(name: string | null): EntityDisplayState {
  if (name === null) return "deleted";
  if (name === "") return "unnamed";
  return "resolved";
}

export function shortLogId(id: string, size = 8): string {
  return size > 0 ? id.slice(-size) : id;
}

/** 实体未命名或已删除时用短 ID 兜底；已删除额外标注。 */
export function entityFacetLabel(id: string, name: string | null): string {
  if (name === null) return `（已删除）${shortLogId(id)}`;
  if (name === "") return `未命名（${shortLogId(id)}）`;
  return name;
}

export type AccountRef =
  | { kind: "unknown" }
  | { kind: "unbound" }
  | { kind: "actual"; id: string; state: EntityDisplayState };

/** id 为 null = 历史未知；空串 = 事件时未绑定；其余按实际账户解析。 */
export function classifyAccountRef(
  id: string | null,
  name: string | null,
): AccountRef {
  if (id === null) return { kind: "unknown" };
  if (id === "") return { kind: "unbound" };
  return { kind: "actual", id, state: entityDisplayState(name) };
}

export interface LogFacetOption {
  value: string;
  label: string;
}

export function consumerFacetOptions(facets: LogFacets): LogFacetOption[] {
  return facets.consumers.map((consumer) => ({
    value: consumer.id,
    label: entityFacetLabel(consumer.id, consumer.name),
  }));
}

export function acmeAccountFacetOptions(facets: LogFacets): LogFacetOption[] {
  const options = facets.acmeAccounts.map((account) => ({
    value: account.id,
    label: entityFacetLabel(account.id, account.name),
  }));
  if (facets.hasUnknownAccount) {
    options.push({ value: ACCOUNT_FILTER_UNKNOWN, label: "未知" });
  }
  if (facets.hasUnboundAccount) {
    options.push({ value: ACCOUNT_FILTER_UNBOUND, label: "未绑定" });
  }
  return options;
}

export const DEFAULT_LOG_RETENTION_DAYS = 30;
export const MAX_LOG_RETENTION_DAYS = 3650;

const DAY_MS = 24 * 60 * 60 * 1000;

export function parseLogRetentionDays(raw: string | null | undefined): number {
  const value = raw?.trim();
  if (!value || !/^\d+$/.test(value)) return DEFAULT_LOG_RETENTION_DAYS;

  const days = Number(value);
  if (
    !Number.isSafeInteger(days) ||
    days < 1 ||
    days > MAX_LOG_RETENTION_DAYS
  ) {
    return DEFAULT_LOG_RETENTION_DAYS;
  }
  return days;
}

export function logRetentionCutoff(now: Date, retentionDays: number): string {
  return new Date(now.getTime() - retentionDays * DAY_MS).toISOString();
}
