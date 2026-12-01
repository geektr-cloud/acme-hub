/**
 * 在 isolate 内共享在途任务，并保留成功结果对应的 Promise。
 * 失败时只清除本次引用，后续调用可以重试；其他调用方仍收到原失败 Promise。
 */
export const createRetainedSingleflight = <T>(
  task: () => Promise<T>,
): (() => Promise<T>) => {
  let retained: Promise<T> | undefined;

  return () => {
    if (retained) return retained;

    const pending = task();
    retained = pending;
    void pending.catch(() => {
      if (retained === pending) retained = undefined;
    });
    return pending;
  };
};
