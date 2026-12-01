import { z } from "zod";

/** 公开 settings；auth 内部 key 由 auth 模块直接访问，不能在此暴露。 */
export const KEYS = [
  "renew_window_ratio",
  "log_retention_days",
  "certificate_reclaim_wait_days",
] as const;

export const settings = z.object({
  renew_window_ratio: z.string(),
  log_retention_days: z.string(),
  certificate_reclaim_wait_days: z.string(),
});

export type Settings = z.infer<typeof settings>;

export const upsert = { body: settings.partial() };
