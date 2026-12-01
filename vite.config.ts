import { fileURLToPath, URL } from "node:url";

import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
import vueDevTools from "vite-plugin-vue-devtools";
import tailwindcss from "@tailwindcss/vite";

import { cloudflare } from "@cloudflare/vite-plugin";

// https://vite.dev/config/
export default defineConfig({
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
});
