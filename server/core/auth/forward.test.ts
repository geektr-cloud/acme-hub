import { Hono } from "hono";
import { describe, expect, it } from "vitest";
import { forwardAuthRequest } from "./forward";

const mountPath = "/api/auth/passkey";

describe("auth route forwarding", () => {
  it("strips only the mount prefix and preserves method, body, Origin and search", async () => {
    const inner = new Hono().post("/register/options", async (c) =>
      c.json({
        path: new URL(c.req.url).pathname,
        search: new URL(c.req.url).search,
        method: c.req.method,
        origin: c.req.header("origin"),
        body: await c.req.text(),
      }),
    );
    const outer = new Hono().all("/api/auth/passkey/*", (c) =>
      forwardAuthRequest(c, mountPath, inner),
    );

    const response = await outer.request(
      "https://acme.example/api/auth/passkey/register/options?source=bootstrap",
      {
        method: "POST",
        headers: { origin: "https://acme.example" },
        body: "payload",
      },
    );

    expect(await response.json()).toEqual({
      path: "/register/options",
      search: "?source=bootstrap",
      method: "POST",
      origin: "https://acme.example",
      body: "payload",
    });
  });
});
