/** `completed` 事件的获取活动确认缓存（按 certHash 隔离）。 */
export type CompletionGuard = {
  /** 转发事件：只有真正发送的 `completed` 才确认，每个 certHash 至多确认一次。 */
  onEvent(event: { type: string }, certHash: string): Promise<void>;
  /** 直接确认某个 certHash（JSON 成功返回前使用），与 `onEvent` 共享去重。 */
  confirm(certHash: string): Promise<void>;
};

/**
 * 按 certHash 隔离的 `completed` 确认缓存。
 *
 * 一个请求可能转发来自不同 certHash 的 `completed`（重叠域名的其他 owner），
 * 也可能重复转发同一 certHash。确认必须落在该事件自己的 certHash 对应的
 * Certificate 行上，不能让不同 hash 互相顶替，也不能因为请求级「已确认」
 * 标记就跳过另一个 hash。
 *
 * 仅用于顺序转发（调用方逐个 await）；不保证并发调用下的去重。
 */
export function createCompletionGuard(
  confirmHash: (certHash: string) => Promise<void>,
): CompletionGuard {
  const confirmed = new Set<string>();

  const confirm = async (certHash: string): Promise<void> => {
    if (confirmed.has(certHash)) return;
    await confirmHash(certHash);
    confirmed.add(certHash);
  };

  return {
    onEvent: async (event, certHash) => {
      if (event.type !== "completed") return;
      await confirm(certHash);
    },
    confirm,
  };
}
