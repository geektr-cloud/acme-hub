import { Hono } from "hono";
import { zValidator } from "@hono/zod-validator";
import { z } from "zod";
import { clampLimit } from "@geektr.cloud/acrux-server";
import { parseAccountFilter } from "./schema";
import { listLogs } from "./service";

const querySchema = z.object({
  page: z.coerce.number().int().min(1).catch(1),
  limit: clampLimit(20, 100),
  consumerId: z.string().optional(),
  account: z.string().optional(),
});

export const logRoutes = new Hono().get(
  "/",
  zValidator("query", querySchema),
  async (c) => {
    const { page, limit, consumerId, account } = c.req.valid("query");
    const result = await listLogs({
      page,
      limit,
      consumerId: consumerId || null,
      account: parseAccountFilter(account),
    });
    return c.json(result);
  },
);
