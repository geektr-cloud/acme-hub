import { drizzle } from "drizzle-orm/d1";
import { env } from "cloudflare:workers";
import * as schema from "./schema";

// drizzle-orm 1.0.0-rc.6 no longer accepts `schema` in the D1 driver config
// (same as apps/kitchen-sink): `db.query.*` is unused here, so the schema module
// is only re-exported for consumers.
export const db = drizzle(env.DB);
export { schema };
