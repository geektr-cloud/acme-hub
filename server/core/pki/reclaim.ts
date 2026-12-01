/** 证书回收等待时间（天）：超过该时长未获取完整材料即视为闲置。 */
export const DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS = 180;
export const MAX_CERTIFICATE_RECLAIM_WAIT_DAYS = 3650;

const DAY_MS = 24 * 60 * 60 * 1000;

/**
 * 解析 `certificate_reclaim_wait_days` 设置值。
 * 空值、非整数或超出 1–3650 的输入一律回退默认值；该设置没有禁用值。
 */
export function parseCertificateReclaimWaitDays(
  raw: string | null | undefined,
): number {
  const value = raw?.trim();
  if (!value || !/^\d+$/.test(value)) {
    return DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS;
  }

  const days = Number(value);
  if (
    !Number.isSafeInteger(days) ||
    days < 1 ||
    days > MAX_CERTIFICATE_RECLAIM_WAIT_DAYS
  ) {
    return DEFAULT_CERTIFICATE_RECLAIM_WAIT_DAYS;
  }
  return days;
}

/**
 * 闲置清理截止点：`now` 往前推整天（UTC，保留毫秒）。
 * 闲置基准为 `COALESCE(lastFetchedAt, createdAt)`，严格早于该点才可清理。
 */
export function certificateReclaimCutoff(now: Date, waitDays: number): string {
  return new Date(now.getTime() - waitDays * DAY_MS).toISOString();
}
