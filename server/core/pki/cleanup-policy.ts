/**
 * 闲置清理需要按域名加锁的目标集合。
 *
 * 空 SAN、空白域名不构成可加锁目标：没有锁的证书不允许删除，调用方必须跳过。
 * 重复域名只保留一个，避免重复申请同一把锁。证书材料为空不影响该判定。
 */
export function cleanupLockTargets(
  sans: string[] | null | undefined,
): string[] {
  const targets = new Set<string>();
  for (const domain of sans ?? []) {
    if (typeof domain === "string" && domain.length > 0) {
      targets.add(domain);
    }
  }
  return [...targets];
}
