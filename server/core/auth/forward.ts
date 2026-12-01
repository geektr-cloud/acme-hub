import type { Context } from "hono";

interface RouteFetcher {
  fetch(request: Request): Response | Promise<Response>;
}

/** 保留 method、body、Origin 与 query，只剥离父路由的挂载前缀。 */
export const forwardAuthRequest = (
  c: Context,
  mountPath: string,
  routes: RouteFetcher,
): Response | Promise<Response> => {
  const url = new URL(c.req.url);
  url.pathname = url.pathname.slice(mountPath.length) || "/";
  return routes.fetch(new Request(url, c.req.raw));
};
