export const FETCH_THROTTLE_MS = 24 * 60 * 60 * 1000;

/**
 * 是否推进证书的 `lastFetchedAt`。
 *
 * 语义与落库的条件更新保持一致：`NULL` 或距上次获取严格超过 24 小时才写；
 * 距上次获取「小于等于」24 小时不写，但仍算获取成功。无法解析的当前值按 `NULL` 处理。
 *
 * 生产路径的判定以数据库当前值为准（见 `fetch-activity.ts`），本函数只固定边界语义。
 */
export function shouldAdvanceFetch(
  nowMs: number,
  current: string | null | undefined,
): boolean {
  if (current === null || current === undefined) return true;

  const currentMs = Date.parse(current);
  if (Number.isNaN(currentMs)) return true;

  return nowMs - currentMs > FETCH_THROTTLE_MS;
}
