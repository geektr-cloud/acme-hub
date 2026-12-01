import { format } from "date-fns";

/** Absolute `yyyy-MM-dd HH:mm:ss` timestamp for native `title` tooltips. */
export function formatAbsoluteTimestamp(
  value: string | null | undefined,
): string {
  if (!value) return "";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "";
  return format(date, "yyyy-MM-dd HH:mm:ss");
}
