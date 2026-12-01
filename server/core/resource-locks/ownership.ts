/** 锁行的最小所有权视图。 */
export type LockOwnerRow = { id: string; owner: string };

/**
 * 请求的全部锁 id 是否都存在且由 `owner` 持有。
 *
 * 加锁后回读用它判定成功：任一 id 缺失或被其他 owner 占用即失败。
 */
export function ownsEveryLock(
  ids: string[],
  rows: LockOwnerRow[],
  owner: string,
): boolean {
  if (ids.length === 0) return true;
  const owned = new Set(
    rows.filter((row) => row.owner === owner).map((row) => row.id),
  );
  return ids.every((id) => owned.has(id));
}
