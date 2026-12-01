import { z } from "zod";

export const logItem = z.object({
  id: z.string(),
  consumerId: z.string(),
  consumerName: z.string().nullable(),
  event: z.string(),
  description: z.string(),
  createdAt: z.string(),
});

export type LogItem = z.infer<typeof logItem>;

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
