import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import { writeFileSync } from "node:fs";

export default defineConfig({
  plugins: [
    react(),
    {
      name: "keep-go-embed-placeholder",
      closeBundle() {
        writeFileSync(
          new URL("../internal/panel/web/README.txt", import.meta.url),
          "此目录由 pnpm --dir frontend build 生成。构建 Go 程序前必须先构建前端。\n",
        );
      },
    },
  ],
  build: { outDir: "../internal/panel/web", emptyOutDir: true },
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      "/api": {
        target: "http://127.0.0.1:8390",
        changeOrigin: true,
        configure(proxy) {
          proxy.on("proxyReq", (req) => req.removeHeader("origin"));
        },
      },
      "/favicon.png": "http://127.0.0.1:8390",
    },
  },
});
