import { readFileSync } from "node:fs";
import { fileURLToPath, URL } from "node:url";

import { defineConfig, loadEnv } from "vite";
import { createJiti } from "jiti";
import vue from "@vitejs/plugin-vue";
import vueDevTools from "vite-plugin-vue-devtools";
import tailwindcss from "@tailwindcss/vite";

import { cloudflare } from "@cloudflare/vite-plugin";

interface WranglerConfig {
  vars?: { PUBLIC_ORIGIN?: string };
}

const jiti = createJiti(import.meta.url);
const wranglerConfigFilename = fileURLToPath(
  new URL("./wrangler.jsonc", import.meta.url),
);

function readPublicOrigin(mode: string, requireHttps: boolean) {
  const env = loadEnv(mode, process.cwd(), "PUBLIC_ORIGIN");
  const value =
    env.PUBLIC_ORIGIN ??
    (
      jiti.evalModule(
        `module.exports = ${readFileSync(wranglerConfigFilename, "utf8")}`,
        { filename: wranglerConfigFilename },
      ) as WranglerConfig
    ).vars?.PUBLIC_ORIGIN;
  const requirement =
    "PUBLIC_ORIGIN must be an absolute HTTP(S) origin without userinfo, path, query, or fragment; production requires HTTPS";

  if (
    !value ||
    value !== value.trim() ||
    !/^https?:\/\/[^/?#\\]+\/?$/i.test(value) ||
    value.includes("@")
  ) {
    throw new Error(`${requirement} (for example, https://acme.geektr.cloud)`);
  }

  let url: URL;
  try {
    url = new URL(value);
  } catch {
    throw new Error(requirement);
  }

  if (requireHttps && url.protocol !== "https:") {
    throw new Error(requirement);
  }

  return url.origin;
}

// https://vite.dev/config/
export default defineConfig(({ command, mode }) => ({
  define: {
    __ACMEHUB_PUBLIC_ORIGIN__: JSON.stringify(
      readPublicOrigin(mode, command === "build"),
    ),
  },
  plugins: [vue(), vueDevTools(), cloudflare(), tailwindcss()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
      "@server": fileURLToPath(new URL("./server", import.meta.url)),
    },
  },
  environments: {
    client: {
      build: {
        rolldownOptions: {
          output: {
            codeSplitting: {
              groups: [
                {
                  name: "vendor-vue",
                  priority: 30,
                  test: /[\\/]node_modules[\\/](?:@vue[\\/]|vue[\\/]|vue-router[\\/]|pinia[\\/]|@vueuse[\\/])/,
                },
                {
                  name: "vendor-reka",
                  priority: 20,
                  test: /[\\/]node_modules[\\/](?:reka-ui[\\/]|@floating-ui[\\/]|@internationalized[\\/]|aria-hidden[\\/]|defu[\\/]|ohash[\\/])/,
                },
                {
                  name: "vendor-modal",
                  priority: 10,
                  test: /[\\/]node_modules[\\/]vue-final-modal[\\/]/,
                },
              ],
            },
          },
        },
      },
    },
  },
}));
